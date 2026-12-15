// Package overfield 是开放空间游戏服务端（Lolo）MGP 接口的调用（游戏服务端 Lolo/README.md「Momoko 管理接口」）：
// 每个函数对应一个 MGP 接口，筛选与分页由服务端完成，返回解码好的内容（api/gen/v1/overfield 的类型）。
package overfield

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	of "momoko/api/gen/v1/overfield"
	"momoko/pkg/mgp"
)

// ID 是开放空间的游戏 id。
const ID = "overfield"

// Client 调用一台开放空间服务器的 MGP。
type Client struct {
	c *mgp.Client
}

func New(c *mgp.Client) *Client {
	return &Client{c: c}
}

var decoder = protojson.UnmarshalOptions{DiscardUnknown: true}

func decode(raw []byte, out proto.Message) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return decoder.Unmarshal(raw, out)
}

func get[T any, P interface {
	*T
	proto.Message
}](ctx context.Context, c *mgp.Client, path string, q url.Values) (*T, error) {
	raw, err := c.Get(ctx, path, q)
	if err != nil {
		return nil, err
	}
	out := P(new(T))
	if err := decode(raw, out); err != nil {
		return nil, err
	}
	return out, nil
}

// operate 执行一次操作，回包解码为 OperationData。
func (g *Client) operate(ctx context.Context, path string, body any, opt mgp.OperationOptions) (*of.OperationData, error) {
	if body == nil {
		body = map[string]any{}
	}
	r, err := g.c.Operate(ctx, http.MethodPost, path, body, opt)
	if err != nil {
		return nil, err
	}
	out := &of.OperationData{}
	if err := decode(r.Data, out); err != nil {
		return nil, err
	}
	return out, nil
}

func page(q url.Values, cursor string, limit int32) url.Values {
	if q == nil {
		q = url.Values{}
	}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(int(limit)))
	}
	return q
}

func list(q url.Values, key string, v []string) {
	var keep []string
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			keep = append(keep, s)
		}
	}
	if len(keep) > 0 {
		q.Set(key, strings.Join(keep, ","))
	}
}

func playerPath(pid string) string {
	return "/players/" + url.PathEscape(pid)
}

// ---------------- 服务器 ----------------

func (g *Client) Manifest(ctx context.Context) (*of.Manifest, error) {
	return get[of.Manifest](ctx, g.c, "/manifest", nil)
}

func (g *Client) Status(ctx context.Context) (*of.Status, error) {
	return get[of.Status](ctx, g.c, "/status", nil)
}

// ItemFilter GET /items 的筛选：IDs 不为空时只取这些物品，否则 Q 匹配名称的一部分或 ID，Types 为物品种类（of.Item 的 type，为空不限）。
type ItemFilter struct {
	Q     string
	IDs   []int32
	Types []string
}

func (g *Client) Items(ctx context.Context, f ItemFilter, cursor string, limit int32) (*of.ItemPage, error) {
	v := url.Values{}
	if q := strings.TrimSpace(f.Q); q != "" {
		v.Set("q", q)
	}
	ids := make([]string, 0, len(f.IDs))
	for _, id := range f.IDs {
		ids = append(ids, strconv.Itoa(int(id)))
	}
	list(v, "ids", ids)
	list(v, "types", f.Types)
	return get[of.ItemPage](ctx, g.c, "/items", page(v, cursor, limit))
}

// ---------------- 玩家 ----------------

// PlayerFilter GET /players 的筛选：Q 匹配玩家 ID、登录账号 ID、账号名或昵称的一部分；Filter 为 all / online。
type PlayerFilter struct {
	Q           string
	Filter      string
	PIDs        []string
	ExcludePIDs []string
}

func (g *Client) Players(ctx context.Context, f PlayerFilter, cursor string, limit int32) (*of.PlayerPage, error) {
	q := url.Values{}
	if f.Q != "" {
		q.Set("q", f.Q)
	}
	if f.Filter != "" {
		q.Set("filter", f.Filter)
	}
	list(q, "pids", f.PIDs)
	list(q, "excludePids", f.ExcludePIDs)
	return get[of.PlayerPage](ctx, g.c, "/players", page(q, cursor, limit))
}

// Player 玩家条目、概览与限制。MGP 把条目的字段与 overview、forbiddens 放在同一层，分两次解码。
func (g *Client) Player(ctx context.Context, pid string) (*of.PlayerDetail, error) {
	raw, err := g.c.Get(ctx, playerPath(pid), nil)
	if err != nil {
		return nil, err
	}
	out := &of.PlayerDetail{}
	if err := decode(raw, out); err != nil {
		return nil, err
	}
	out.Player = &of.Player{}
	if err := decode(raw, out.Player); err != nil {
		return nil, err
	}
	return out, nil
}

func (g *Client) PlayerPayOrders(ctx context.Context, pid string, limit int32) (*of.PayOrderPage, error) {
	return get[of.PayOrderPage](ctx, g.c, playerPath(pid)+"/pay-orders", page(nil, "", limit))
}

// PlayerByPassport 通行证用户（uid）在这台服务器上的玩家：玩家用启动票据登录时游戏按 uid 找到或新建账号；
// 还没进过游戏时错误码为 mgp.CodePlayerNotFound。
func (g *Client) PlayerByPassport(ctx context.Context, uid string) (*of.Player, error) {
	return get[of.Player](ctx, g.c, "/passport/users/"+url.PathEscape(uid), nil)
}

// ---------------- 对玩家的操作 ----------------

// Mail 邮件内容：Days 为有效天数（0 为不过期）。
type Mail struct {
	Sender  string        `json:"sender"`
	Title   string        `json:"title"`
	Content string        `json:"content"`
	Days    uint32        `json:"days"`
	Items   []*of.ItemNum `json:"items"`
}

type itemNum struct {
	ID  int32 `json:"id"`
	Num int64 `json:"num"`
}

func items(list []*of.ItemNum) []itemNum {
	out := make([]itemNum, 0, len(list))
	for _, it := range list {
		out = append(out, itemNum{ID: it.GetId(), Num: int64(it.GetNum())})
	}
	return out
}

func mailBody(m Mail) map[string]any {
	return map[string]any{
		"sender":  m.Sender,
		"title":   m.Title,
		"content": m.Content,
		"days":    m.Days,
		"items":   items(m.Items),
	}
}

// Kick 踢下线：游戏作废这个号的登录凭据，在线的下线；不在线也成功，online 为调用时是否在线。
func (g *Client) Kick(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/kick", nil, opt)
}

// Forbid 设置一项限制（type 见 of.Forbidden），到 until（0 为永久）。
func (g *Client) Forbid(ctx context.Context, pid string, kind int32, until int64, reason string, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/forbid", map[string]any{"type": kind, "until": until, "reason": reason}, opt)
}

func (g *Client) Unforbid(ctx context.Context, pid string, kind int32, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/unforbid", map[string]any{"type": kind}, opt)
}

func (g *Client) Freeze(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/freeze", nil, opt)
}

func (g *Client) Mail(ctx context.Context, pid string, m Mail, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/mail", map[string]any{"mail": mailBody(m)}, opt)
}

// GrantItems 直接发放物品（不经邮件）：all 时把 types 种类的全部物品补到最大数量，否则发放 list（须属于这些种类）。
func (g *Client) GrantItems(ctx context.Context, pid string, types []string, all bool, list []*of.ItemNum, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/items", map[string]any{"types": types, "all": all, "items": items(list)}, opt)
}

func (g *Client) RecycleSpeech(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/speech/recycle", nil, opt)
}

func (g *Client) SetTags(ctx context.Context, pid string, tags uint32, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/tags", map[string]any{"tags": tags}, opt)
}

// SetTimeOffset 玩家时间相对真实时间的偏移（秒）。
func (g *Client) SetTimeOffset(ctx context.Context, pid string, offset int64, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/time-offset", map[string]any{"offset": offset}, opt)
}

// AddBuff system 1 为全局 buff，2 为生活 buff，持续 seconds 秒。
func (g *Client) AddBuff(ctx context.Context, pid string, system int32, id uint32, seconds int64, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/buff", map[string]any{"system": system, "id": id, "seconds": seconds}, opt)
}

// ConditionEvent 条件进度：Cond 为 EAchieveCondition，Params 与成就参数逐位比较，Set 时进度取 Value，否则累加。
type ConditionEvent struct {
	Cond   int32   `json:"cond"`
	Params []int32 `json:"params"`
	Value  uint64  `json:"value"`
	Set    bool    `json:"set"`
}

func (g *Client) ReportConditions(ctx context.Context, pid string, events []ConditionEvent, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/conditions", map[string]any{"events": events}, opt)
}

func (g *Client) SubmitQuestionnaire(ctx context.Context, pid string, id uint32, valid bool, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, playerPath(pid)+"/questionnaires/"+strconv.FormatUint(uint64(id), 10)+"/submit", map[string]any{"valid": valid}, opt)
}

// ---------------- 邮件与兑换码 ----------------

func (g *Client) GlobalMails(ctx context.Context, cursor string, limit int32) (*of.GlobalMailPage, error) {
	return get[of.GlobalMailPage](ctx, g.c, "/mails", page(nil, cursor, limit))
}

// SendMail target 为 all（全服邮件）或 players（逐个发给 pids）。
func (g *Client) SendMail(ctx context.Context, target string, pids []string, m Mail, opt mgp.OperationOptions) (*of.OperationData, error) {
	if pids == nil {
		pids = []string{}
	}
	return g.operate(ctx, "/mails", map[string]any{"target": target, "pids": pids, "mail": mailBody(m)}, opt)
}

func (g *Client) Codes(ctx context.Context, q, cursor string, limit int32) (*of.CodePage, error) {
	v := url.Values{}
	if q = strings.TrimSpace(q); q != "" {
		v.Set("q", q)
	}
	return get[of.CodePage](ctx, g.c, "/codes", page(v, cursor, limit))
}

func (g *Client) CodeUses(ctx context.Context, code string, limit int32) (*of.CodeUsePage, error) {
	return get[of.CodeUsePage](ctx, g.c, "/codes/"+url.PathEscape(code)+"/uses", page(nil, "", limit))
}

// CodesInput 新建兑换码：Codes 为指定的码，否则随机生成 Count 个长 Length 的码；StartAt / EndAt 为 Unix 毫秒（0 为不限），
// MaxUses 为全服可兑换次数（0 不限），每名玩家一次。
type CodesInput struct {
	Batch   string        `json:"batch"`
	Codes   []string      `json:"codes"`
	Count   int32         `json:"count"`
	Length  int32         `json:"length"`
	Items   []*of.ItemNum `json:"items"`
	StartAt int64         `json:"startAt"`
	EndAt   int64         `json:"endAt"`
	MaxUses uint32        `json:"maxUses"`
}

func (g *Client) CreateCodes(ctx context.Context, in CodesInput, opt mgp.OperationOptions) (*of.OperationData, error) {
	body := map[string]any{
		"batch":   in.Batch,
		"items":   items(in.Items),
		"startAt": in.StartAt,
		"endAt":   in.EndAt,
		"maxUses": in.MaxUses,
	}
	if len(in.Codes) > 0 {
		body["codes"] = in.Codes
	} else {
		body["count"], body["length"] = in.Count, in.Length
	}
	return g.operate(ctx, "/codes", body, opt)
}

func (g *Client) SetCodeDisabled(ctx context.Context, code string, disabled bool, opt mgp.OperationOptions) (*of.OperationData, error) {
	action := "/enable"
	if disabled {
		action = "/disable"
	}
	return g.operate(ctx, "/codes/"+url.PathEscape(code)+action, nil, opt)
}

// ---------------- 运营 ----------------

func (g *Client) RollNotices(ctx context.Context) (*of.RollNoticePage, error) {
	return get[of.RollNoticePage](ctx, g.c, "/notices/roll", nil)
}

// RollNotice 定时的滚动公告：StartAt–EndAt（Unix 毫秒）内每 IntervalSeconds 秒推送一次。
type RollNotice struct {
	ID              uint32 `json:"id"`
	Text            string `json:"text"`
	StartAt         int64  `json:"startAt"`
	EndAt           int64  `json:"endAt"`
	IntervalSeconds int64  `json:"intervalSeconds"`
}

func (g *Client) SetRollNotice(ctx context.Context, n RollNotice, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, "/notices/roll", n, opt)
}

func (g *Client) SendRollNotice(ctx context.Context, text string, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, "/notices/roll/send", map[string]any{"text": text}, opt)
}

func (g *Client) DeleteRollNotice(ctx context.Context, id uint32, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, "/notices/roll/"+strconv.FormatUint(uint64(id), 10)+"/delete", nil, opt)
}

func (g *Client) SendSystemChat(ctx context.Context, text string, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, "/chat/system", map[string]any{"text": text}, opt)
}

func (g *Client) RecommendChannels(ctx context.Context) (*of.RecommendChannelPage, error) {
	return get[of.RecommendChannelPage](ctx, g.c, "/chat/recommend", nil)
}

// RecommendChannel 推荐的场景频道。
type RecommendChannel struct {
	Channel  uint32 `json:"channel"`
	ImageURL string `json:"imageUrl"`
	ImageID  string `json:"imageId"`
	Title    string `json:"title"`
}

func (g *Client) SetRecommendChannels(ctx context.Context, channels []RecommendChannel, opt mgp.OperationOptions) (*of.OperationData, error) {
	if channels == nil {
		channels = []RecommendChannel{}
	}
	return g.operate(ctx, "/chat/recommend", map[string]any{"items": channels}, opt)
}

func (g *Client) ClosedModules(ctx context.Context) (*of.ClosedModulePage, error) {
	return get[of.ClosedModulePage](ctx, g.c, "/modules", nil)
}

// SetModule 关闭或开放功能（module 1–8；1 卡池、2 活动须给出关闭的 ids）。
func (g *Client) SetModule(ctx context.Context, module uint32, ids []uint32, closed bool, opt mgp.OperationOptions) (*of.OperationData, error) {
	action := "/open"
	if closed {
		action = "/close"
	}
	if ids == nil {
		ids = []uint32{}
	}
	return g.operate(ctx, "/modules/"+strconv.FormatUint(uint64(module), 10)+action, map[string]any{"ids": ids}, opt)
}

// PushHotfix 向在线玩家推送客户端热修补丁地址；pids 为空时推送全部在线玩家。
func (g *Client) PushHotfix(ctx context.Context, patchURL string, pids []string, opt mgp.OperationOptions) (*of.OperationData, error) {
	if pids == nil {
		pids = []string{}
	}
	return g.operate(ctx, "/hotfix", map[string]any{"url": patchURL, "pids": pids}, opt)
}

func (g *Client) Questionnaires(ctx context.Context) (*of.QuestionnairePage, error) {
	return get[of.QuestionnairePage](ctx, g.c, "/questionnaires", nil)
}

// Questionnaire 问卷：StartAt–EndAt（Unix 毫秒，0 不限）内显示给未提交的玩家。
type Questionnaire struct {
	ID      uint32 `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	StartAt int64  `json:"startAt"`
	EndAt   int64  `json:"endAt"`
}

func (g *Client) SetQuestionnaire(ctx context.Context, q Questionnaire, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, "/questionnaires", q, opt)
}

func (g *Client) DeleteQuestionnaire(ctx context.Context, id uint32, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, "/questionnaires/"+strconv.FormatUint(uint64(id), 10)+"/delete", nil, opt)
}

func (g *Client) Reports(ctx context.Context, cursor string, limit int32) (*of.ReportPage, error) {
	return get[of.ReportPage](ctx, g.c, "/reports", page(nil, cursor, limit))
}

// ExpressOrders since（Unix 毫秒）以来填写的收货地址；0 为 30 天前。
func (g *Client) ExpressOrders(ctx context.Context, since int64) (*of.ExpressOrderPage, error) {
	q := url.Values{}
	if since > 0 {
		q.Set("since", strconv.FormatInt(since, 10))
	}
	return get[of.ExpressOrderPage](ctx, g.c, "/express-orders", q)
}

// ---------------- 订单、照片与活动 ----------------

func payOrderPath(id string) string {
	return "/pay/orders/" + url.PathEscape(id)
}

func (g *Client) PayOrder(ctx context.Context, id string) (*of.PayOrder, error) {
	return get[of.PayOrder](ctx, g.c, payOrderPath(id), nil)
}

// ConfirmPayOrder 不经 Momoko 确认订单已付款并发货（补单）。
func (g *Client) ConfirmPayOrder(ctx context.Context, id string, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, payOrderPath(id)+"/confirm", nil, opt)
}

// ClosePayOrder 关闭待付款的订单（同时在 Momoko 关单）。
func (g *Client) ClosePayOrder(ctx context.Context, id string, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, payOrderPath(id)+"/close", nil, opt)
}

func (g *Client) AuditPhoto(ctx context.Context, code string, pass bool, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, "/photos/"+url.PathEscape(code)+"/audit", map[string]any{"pass": pass}, opt)
}

func (g *Client) SetActivityProgress(ctx context.Context, id uint32, progress int64, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, "/activities/"+strconv.FormatUint(uint64(id), 10)+"/progress", map[string]any{"progress": progress}, opt)
}

// DrawKoi 锦鲤开奖：抽 winners 个，以邮件寄出 items。
func (g *Client) DrawKoi(ctx context.Context, id uint32, winners int32, prize []*of.ItemNum, opt mgp.OperationOptions) (*of.OperationData, error) {
	return g.operate(ctx, "/activities/"+strconv.FormatUint(uint64(id), 10)+"/koi", map[string]any{"winners": winners, "items": items(prize)}, opt)
}
