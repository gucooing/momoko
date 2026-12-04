package biz

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/pkg/mgp"
)

// GM 配置文档：游戏服务端的数据文件（卡池、公告……），由实现了 mgp.ConfigEditor 的游戏提供。
// Momoko 保存草稿与已发布的版本；发布时写回游戏服务端（热重载），并记一条 config.publish GM 记录。

// configEditor 服务器所属游戏的配置编辑与它的 MGP 客户端；游戏没有可编辑的配置时为 ErrGmGameUnsupported。
func (uc *GmUsecase) configEditor(ctx context.Context, serverID string) (*gen.GameServer, mgp.ConfigEditor, *mgp.Client, error) {
	s, err := uc.servers.Get(ctx, serverID)
	if err != nil {
		return nil, nil, nil, err
	}
	g, c, err := uc.gameOf(s)
	if err != nil {
		return nil, nil, nil, err
	}
	ed, ok := g.(mgp.ConfigEditor)
	if !ok {
		return nil, nil, nil, ErrGmGameUnsupported
	}
	return s, ed, c, nil
}

// configDoc 一份配置文档的定义。
func configDoc(ed mgp.ConfigEditor, id string) (mgp.ConfigDoc, error) {
	for _, d := range ed.ConfigDocs() {
		if d.ID == id {
			return d, nil
		}
	}
	return mgp.ConfigDoc{}, ErrGmConfigUnknown
}

// configError 游戏服务端读写配置的错误。
func configError(err error) error {
	if errors.Is(err, mgp.ErrUnknownConfig) {
		return ErrGmConfigUnknown
	}
	return GameMGPError(err)
}

// Config 读一份配置文档：服务端内容与 revision、草稿与最近发布。
func (uc *GmUsecase) Config(ctx context.Context, serverID, id string) (*v1.GetGmConfigResponse, error) {
	_, ed, c, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	d, err := configDoc(ed, id)
	if err != nil {
		return nil, err
	}
	doc, err := ed.ReadConfig(ctx, c, id)
	if err != nil {
		return nil, configError(err)
	}
	out := &v1.GmConfigDomain{Id: id, Title: d.Title, File: doc.File, Revision: doc.Revision}
	if draft, err := uc.repo.GetConfigDraft(ctx, serverID, id); err == nil && draft != nil {
		out.Draft = configDraftProto(draft)
	}
	if last, err := uc.repo.LastPublished(ctx, serverID); err == nil {
		if r, ok := last[id]; ok {
			out.LastSeq, out.LastPublishedBy = int32(r.Seq), r.AuthorName
			if r.PublishedAt != nil {
				out.LastPublishedAt = timestamppb.New(*r.PublishedAt)
			}
		}
	}
	return &v1.GetGmConfigResponse{Domain: out, Content: string(doc.Content)}, nil
}

// SaveConfigDraft 保存草稿（每份配置文档一份）。
func (uc *GmUsecase) SaveConfigDraft(ctx context.Context, actor GmActor, serverID, id, content, baseRevision, comment string) (*v1.GmConfigDraft, error) {
	_, ed, _, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if _, err := configDoc(ed, id); err != nil {
		return nil, err
	}
	if !validJSON(content) {
		return nil, ErrGmConfigInvalidJSON
	}
	saved, err := uc.repo.SaveConfigDraft(ctx, &gen.GameConfigRevision{
		ServerID:     serverID,
		Domain:       id,
		BaseRevision: baseRevision,
		Content:      content,
		AuthorID:     actor.UserID,
		AuthorName:   actor.Name,
		Comment:      strings.TrimSpace(comment),
	})
	if err != nil {
		return nil, ErrSystem(err)
	}
	return configDraftProto(saved), nil
}

// DiscardConfigDraft 放弃草稿。
func (uc *GmUsecase) DiscardConfigDraft(ctx context.Context, serverID, id string) error {
	_, ed, _, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return err
	}
	if _, err := configDoc(ed, id); err != nil {
		return err
	}
	if err := uc.repo.DeleteConfigDraft(ctx, serverID, id); err != nil {
		return ErrSystem(err)
	}
	return nil
}

// ValidateConfig 用游戏服务端的加载逻辑校验内容（试运行发布，不改变服务端）。
func (uc *GmUsecase) ValidateConfig(ctx context.Context, serverID, id, content string) (*v1.ValidateGmConfigResponse, error) {
	_, ed, c, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if _, err := configDoc(ed, id); err != nil {
		return nil, err
	}
	if !validJSON(content) {
		return &v1.ValidateGmConfigResponse{Valid: false, Error: "invalid JSON"}, nil
	}
	r, err := ed.PublishConfig(ctx, c, id, json.RawMessage(content), "", "", mgp.OperationOptions{DryRun: true})
	if err != nil {
		return nil, configError(err)
	}
	return &v1.ValidateGmConfigResponse{Valid: r.Valid, Error: r.Error}, nil
}

// PublishConfig 发布配置：写回游戏服务端并热重载，记一个版本与一条 config.publish GM 记录。content 为空时发布草稿。
func (uc *GmUsecase) PublishConfig(ctx context.Context, actor GmActor, serverID, id, content, baseRevision, comment string) (*v1.PublishGmConfigResponse, error) {
	s, ed, c, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	d, err := configDoc(ed, id)
	if err != nil {
		return nil, err
	}
	base := baseRevision
	comment = strings.TrimSpace(comment)
	if content == "" {
		draft, _ := uc.repo.GetConfigDraft(ctx, serverID, id)
		if draft == nil {
			return nil, ErrGmConfigNoDraft
		}
		content = draft.Content
		if base == "" {
			base = draft.BaseRevision
		}
	}
	if !validJSON(content) {
		return nil, ErrGmConfigInvalidJSON
	}
	last, _ := uc.repo.LastPublished(ctx, serverID)
	fromSeq := 0
	if r, ok := last[id]; ok {
		fromSeq = r.Seq
	}
	e := &gen.GmExecution{
		ID:           uuid.NewString(),
		ServerID:     s.ID,
		Command:      "config.publish",
		CommandTitle: d.Title,
		Risk:         mgp.RiskHigh,
		TargetKind:   mgp.TargetServer,
		ActorID:      actor.UserID,
		ActorName:    actor.Name,
		ActorKind:    gmActorKind(actor.Kind),
		Channel:      gmChannel(actor.Channel),
		ClientIP:     actor.IP,
		Platform:     actor.Platform,
		Params:       "{}",
		Summary: map[string]string{
			"domain":  id,
			"title":   d.Title,
			"fromSeq": strconv.Itoa(fromSeq),
			"toSeq":   strconv.Itoa(fromSeq + 1),
			"comment": comment,
		},
		Status:    "running",
		RequestID: "momoko-" + uuid.NewString(),
		Source:    "config:" + id,
	}
	if e, err = uc.repo.CreateExecution(ctx, e); err != nil {
		return nil, ErrSystem(err)
	}
	start := time.Now()
	r, err := ed.PublishConfig(ctx, c, id, json.RawMessage(content), base, comment, mgp.OperationOptions{
		IdempotencyKey: e.RequestID,
		Operator:       actor.Name,
	})
	now := time.Now()
	e.DurationMs, e.FinishedAt = int(now.Sub(start).Milliseconds()), &now
	if err != nil {
		e.Status, e.FailedCount, e.ErrorCode, e.ErrorMessage = "failed", 1, mgp.CodeOf(err), err.Error()
		_, _ = uc.repo.SaveExecution(context.WithoutCancel(ctx), e)
		if mgp.CodeOf(err) == "REVISION_MISMATCH" {
			return nil, ErrGmConfigConflict
		}
		return nil, configError(err)
	}
	e.Status, e.SuccessCount = "success", 1
	e.Summary["revision"] = r.Revision
	rev, err := uc.repo.PublishConfig(ctx, &gen.GameConfigRevision{
		ServerID:     s.ID,
		Domain:       id,
		Revision:     r.Revision,
		BaseRevision: base,
		Content:      content,
		AuthorID:     actor.UserID,
		AuthorName:   actor.Name,
		Comment:      comment,
		PublishedAt:  &now,
		ExecutionID:  e.ID,
	})
	if err != nil {
		uc.log.Errorf("record config revision: %v", err)
	}
	seq := fromSeq + 1
	if rev != nil {
		seq = rev.Seq
		e.Summary["toSeq"] = strconv.Itoa(seq)
	}
	_, _ = uc.repo.SaveExecution(context.WithoutCancel(ctx), e)
	return &v1.PublishGmConfigResponse{Revision: r.Revision, Seq: int32(seq), ExecutionId: e.ID}, nil
}

// ConfigDrafts 未发布的草稿（只读数据库，不读游戏服务端；草稿不含内容）。
func (uc *GmUsecase) ConfigDrafts(ctx context.Context, serverID string) ([]*v1.GmConfigDomain, error) {
	_, ed, _, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	items, err := uc.repo.ListConfigDrafts(ctx, serverID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := []*v1.GmConfigDomain{}
	for _, draft := range items {
		d, err := configDoc(ed, draft.Domain)
		if err != nil {
			continue
		}
		out = append(out, &v1.GmConfigDomain{Id: d.ID, Title: d.Title, Draft: configDraftProto(draft)})
	}
	return out, nil
}

// ConfigRevisions 一份配置文档的版本记录。
func (uc *GmUsecase) ConfigRevisions(ctx context.Context, serverID, id string, page, size int32) (*v1.ListGmConfigRevisionsResponse, error) {
	_, ed, _, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if _, err := configDoc(ed, id); err != nil {
		return nil, err
	}
	items, total, err := uc.repo.ListConfigRevisions(ctx, serverID, id, int(page), int(size))
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListGmConfigRevisionsResponse{Total: int32(total)}
	for _, r := range items {
		out.Items = append(out.Items, ConfigRevisionProto(r, false))
	}
	return out, nil
}

// ConfigRevision 某个版本的内容。
func (uc *GmUsecase) ConfigRevision(ctx context.Context, serverID, domain, id string) (*v1.GmConfigRevision, error) {
	_, ed, _, err := uc.configEditor(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if _, err := configDoc(ed, domain); err != nil {
		return nil, err
	}
	r, err := uc.repo.GetConfigRevision(ctx, id)
	if gen.IsNotFound(err) || (err == nil && (r.ServerID != serverID || r.Domain != domain)) {
		return nil, ErrGmConfigRevisionNotFound
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	return ConfigRevisionProto(r, true), nil
}
