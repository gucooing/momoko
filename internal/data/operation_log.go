package data

import (
	"context"
	"fmt"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"

	"momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/operationlog"
	"momoko/pkg/utils"
)

type operationLogRepo struct {
	data *Data
}

func NewOperationLogRepo(data *Data) biz.OperationLogRepo {
	return &operationLogRepo{
		data: data,
	}
}

func (r *operationLogRepo) CreateOperationLog(ctx context.Context, log *v1.OperationLogInfo) error {
	if log == nil {
		return nil
	}
	create := r.data.db.OperationLog.Create().
		SetOperationType(log.OperationType.String()).
		SetSuccess(log.Success).
		SetDetail(log.Detail).
		SetIP(utils.TruncateRunes(log.Ip, utils.ColumnMax)).
		SetUserAgent(utils.TruncateRunes(log.UserAgent, utils.ColumnMax)).
		SetPath(utils.TruncateRunes(log.Path, utils.ColumnMax)).
		SetDurationMs(log.DurationMs).
		SetForwarded(operationLogForwarded(log.Detail)).
		SetOperationTime(log.OperationTime.AsTime())
	if log.UserId != nil && *log.UserId != "" {
		create.SetUserID(*log.UserId)
	}

	return create.Exec(ctx)
}

// operationLogQuery 按请求条件构造查询；withSuccess=false 时忽略「是否成功」条件（用于成功/失败计数）。
func (r *operationLogRepo) operationLogQuery(req *v1.ListOperationLogsRequest, withSuccess bool) *gen.OperationLogQuery {
	query := r.data.db.OperationLog.Query()

	if req.UserId != nil && *req.UserId != "" {
		query = query.Where(operationlog.UserIDEQ(*req.UserId))
	}
	if req.OperationType != nil {
		query = query.Where(operationlog.OperationTypeEQ(req.OperationType.String()))
	}
	if req.Module != nil && *req.Module != "" {
		query = query.Where(operationlog.OperationTypeHasPrefix("OperationType" + *req.Module))
	}
	if withSuccess && req.Success != nil {
		query = query.Where(operationlog.SuccessEQ(*req.Success))
	}
	if req.Path != nil && *req.Path != "" {
		query = query.Where(operationlog.PathEQ(*req.Path))
	}
	if req.Keywords != nil && strings.TrimSpace(*req.Keywords) != "" {
		kw := strings.TrimSpace(*req.Keywords)
		query = query.Where(operationlog.Or(
			operationlog.PathContainsFold(kw),
			operationlog.IPContains(kw),
			operationlog.DetailContainsFold(kw),
		))
	}
	if req.StartTime != nil {
		query = query.Where(operationlog.OperationTimeGTE(req.StartTime.AsTime()))
	}
	if req.EndTime != nil {
		query = query.Where(operationlog.OperationTimeLTE(req.EndTime.AsTime()))
	}
	return query
}

// operationLogForwarded 判断一条记录是否经主控转发到远程节点（详情带 node），或是节点上来自远程主控的操作（详情带 api_key）。
func operationLogForwarded(detail string) bool {
	return strings.Contains(detail, `"node":"`) || strings.Contains(detail, `"api_key":"`)
}

// ListOperationLogs 取一页记录，并返回符合条件的总数和成功 / 失败数（成功 / 失败数忽略「是否成功」条件）。
// 三个数用一条 GROUP BY success 查询得出，按时间范围筛选时只扫覆盖索引，不回表。
func (r *operationLogRepo) ListOperationLogs(ctx context.Context, req *v1.ListOperationLogsRequest) (*biz.OperationLogPage, error) {
	var groups []struct {
		Success bool  `json:"success"`
		Count   int64 `json:"count"`
	}
	if err := r.operationLogQuery(req, false).
		GroupBy(operationlog.FieldSuccess).
		Aggregate(gen.Count()).
		Scan(ctx, &groups); err != nil {
		return nil, err
	}
	page := &biz.OperationLogPage{}
	for _, g := range groups {
		if g.Success {
			page.SuccessCount += g.Count
		} else {
			page.FailedCount += g.Count
		}
	}
	switch {
	case req.Success == nil:
		page.Total = page.SuccessCount + page.FailedCount
	case *req.Success:
		page.Total = page.SuccessCount
	default:
		page.Total = page.FailedCount
	}
	if page.Total == 0 {
		return page, nil
	}

	logs, err := r.operationLogQuery(req, true).
		Order(gen.Desc(operationlog.FieldOperationTime)).
		Offset(int((req.Page - 1) * req.PageSize)).
		Limit(int(req.PageSize)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	page.Logs = logs
	return page, nil
}

// OperationLogStats 统计 since 之后的操作数、失败数、活跃用户数与经主控转发数，以及全部记录数和最早记录时间。
// 今日的四个数用一条聚合查询得出，只扫 (operation_time, success, forwarded, user_id) 覆盖索引。
func (r *operationLogRepo) OperationLogStats(ctx context.Context, since time.Time) (*biz.OperationLogStats, error) {
	var today []struct {
		Total     int64 `json:"total"`
		Failed    int64 `json:"failed"`
		Forwarded int64 `json:"forwarded"`
		Users     int64 `json:"users"`
	}
	sumWhen := func(cond func(*sql.Selector) string, as string) gen.AggregateFunc {
		return func(s *sql.Selector) string {
			return sql.As(fmt.Sprintf("COALESCE(SUM(CASE WHEN %s THEN 1 ELSE 0 END), 0)", cond(s)), as)
		}
	}
	if err := r.data.db.OperationLog.Query().
		Where(operationlog.OperationTimeGTE(since)).
		Aggregate(
			gen.As(gen.Count(), "total"),
			sumWhen(func(s *sql.Selector) string { return "NOT " + s.C(operationlog.FieldSuccess) }, "failed"),
			sumWhen(func(s *sql.Selector) string { return s.C(operationlog.FieldForwarded) }, "forwarded"),
			func(s *sql.Selector) string {
				return sql.As(sql.Count(sql.Distinct(s.C(operationlog.FieldUserID))), "users")
			},
		).
		Scan(ctx, &today); err != nil {
		return nil, err
	}
	out := &biz.OperationLogStats{}
	if len(today) > 0 {
		out.TodayTotal = today[0].Total
		out.TodayFailed = today[0].Failed
		out.TodayForwarded = today[0].Forwarded
		out.TodayActiveUsers = today[0].Users
	}
	n, err := r.data.db.OperationLog.Query().Count(ctx)
	if err != nil {
		return nil, err
	}
	out.Total = int64(n)
	if n > 0 {
		first, err := r.data.db.OperationLog.Query().Order(gen.Asc(operationlog.FieldOperationTime)).First(ctx)
		if err != nil {
			return nil, err
		}
		t := first.OperationTime
		out.EarliestTime = &t
	}
	return out, nil
}

// DeleteOperationLogsBefore 删除操作时间早于 before 的记录，返回删除条数。
func (r *operationLogRepo) DeleteOperationLogsBefore(ctx context.Context, before time.Time) (int64, error) {
	n, err := r.data.db.OperationLog.Delete().Where(operationlog.OperationTimeLT(before)).Exec(ctx)
	return int64(n), err
}
