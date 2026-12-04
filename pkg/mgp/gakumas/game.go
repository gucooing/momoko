package gakumas

import (
	"context"
	"encoding/json"
	"strconv"

	"google.golang.org/protobuf/proto"

	gk "momoko/api/gen/v1/gakumas"
	"momoko/pkg/mgp"
)

// Game 是学マス 给 Momoko 的 GM 适配（mgp.Game）。
type Game struct{}

var _ mgp.Game = Game{}

func (Game) ID() string { return ID }

// 学マス 的 GM 操作。
const (
	OpGiftSend         = "gift.send"
	OpGiftRevoke       = "gift.revoke"
	OpIdolCardGrantAll = "idolCard.grantAll"
	OpSupportGrantAll  = "supportCard.grantAll"
	OpJewelAdjust      = "jewel.adjust"
	OpItemAdjust       = "item.adjust"
	OpAPRefill         = "actionPoint.refill"
	OpExpAdd           = "exp.add"
	OpPlayerKick       = "player.kick"
	OpPlayerBan        = "player.ban"
	OpPlayerUnban      = "player.unban"
	OpPlayerPassword   = "player.password"
	OpPlayerRename     = "player.rename"
	OpSupportRental    = "supportCard.setRental"
	OpMemoryRental     = "memory.setRental"
	OpPvpSetRate       = "pvp.setRate"
	OpPvpResetDaily    = "pvp.resetDaily"
	OpSeminarClear     = "seminar.clear"
	OpSeminarReset     = "seminar.reset"
	OpArchiveExport    = "archive.export"
	OpArchiveBackup    = "archive.backup"
	OpArchiveRestore   = "archive.restore"
	OpMailSend         = "mail.send"
	OpMailRevoke       = "mail.revoke"
	OpMailCancel       = "mail.cancel"
	OpMaintenance      = "maintenance.set"
	OpPayPriceSet      = "pay.price.set"
	OpPayPriceClear    = "pay.price.clear"
)

// operations 学マス 的全部 GM 操作（展示顺序）；SelfService 为可以开放给玩家自助的。
var operations = []mgp.Operation{
	{ID: OpGiftSend, Title: "发送到礼物箱", Group: "发放", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpGiftRevoke, Title: "撤回未领取的礼物", Group: "发放", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpIdolCardGrantAll, Title: "全部偶像卡（含满潜能碎片）", Group: "发放", Risk: mgp.RiskDanger, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpSupportGrantAll, Title: "全部支援卡（满突破）", Group: "发放", Risk: mgp.RiskDanger, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpJewelAdjust, Title: "调整钻石（免费 / 付费）", Group: "资源", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemAdjust, Title: "调整金币与道具", Group: "资源", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpAPRefill, Title: "回满体力", Group: "资源", Risk: mgp.RiskLow, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpExpAdd, Title: "制作人经验 / 等级", Group: "养成", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerKick, Title: "强制下线", Group: "账号", Risk: mgp.RiskLow, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerBan, Title: "封禁", Group: "账号", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerUnban, Title: "解封", Group: "账号", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerPassword, Title: "重置登录密码", Group: "账号", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerRename, Title: "改昵称", Group: "账号", Risk: mgp.RiskLow, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpSupportRental, Title: "设为援助支援卡", Group: "账号", Risk: mgp.RiskLow, Target: mgp.TargetPlayer},
	{ID: OpMemoryRental, Title: "设为援助回忆", Group: "账号", Risk: mgp.RiskLow, Target: mgp.TargetPlayer},
	{ID: OpPvpSetRate, Title: "竞赛：调整 Rate", Group: "玩法", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPvpResetDaily, Title: "竞赛：重置今日次数", Group: "玩法", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpSeminarClear, Title: "研修：标记全部通关并发放奖励", Group: "玩法", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpSeminarReset, Title: "研修：重置进度", Group: "玩法", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpArchiveExport, Title: "导出存档（JSON）", Group: "存档", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpArchiveBackup, Title: "备份当前存档", Group: "存档", Risk: mgp.RiskLow, Target: mgp.TargetPlayer},
	{ID: OpArchiveRestore, Title: "回档到备份", Group: "存档", Risk: mgp.RiskDanger, Target: mgp.TargetPlayer},
	{ID: OpMailSend, Title: "全服补偿 / 定向邮件", Group: "运营", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpMailRevoke, Title: "撤回邮件", Group: "运营", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpMailCancel, Title: "取消定时邮件", Group: "运营", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpMaintenance, Title: "维护模式 / 登录白名单", Group: "运营", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpPayPriceSet, Title: "设置付费商品价格", Group: "支付", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpPayPriceClear, Title: "清除付费商品价格", Group: "支付", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
}

type PayPriceParams struct {
	ID    string `json:"id"`
	Price int64  `json:"price"`
}

func (Game) Operations() []mgp.Operation { return operations }

// 操作参数（记入 GM 记录，审批时按它重放）。

type MessageParams struct {
	Message string `json:"message,omitempty"`
}

type ItemParams struct {
	ItemID   string `json:"itemId"`
	Quantity int64  `json:"quantity"`
}

type JewelParams struct {
	Free int64 `json:"free"`
	Paid int64 `json:"paid"`
}

type ExpParams struct {
	Exp int64 `json:"exp"`
}

type BanParams struct {
	Until     int64  `json:"until,omitempty"`
	Permanent bool   `json:"permanent,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type PasswordParams struct {
	Password string `json:"password"`
}

type NameParams struct {
	Name string `json:"name"`
}

type SupportCardParams struct {
	SupportCardID string `json:"supportCardId"`
}

type MemoryParams struct {
	MemoryID string `json:"memoryId"`
}

type RateParams struct {
	Rate int32 `json:"rate"`
}

type NoteParams struct {
	Note string `json:"note,omitempty"`
}

type RestoreParams struct {
	BackupID int64 `json:"backupId"`
}

type MaintenanceParams struct {
	Enabled   bool     `json:"enabled"`
	Whitelist []string `json:"whitelist"`
}

type MailParams struct {
	MailID string `json:"mailId"`
}

// MailSendParams 发送服务端保存的草稿：StartTime 为开始投递的时间（Unix 毫秒），0 为立即。
type MailSendParams struct {
	MailID    string `json:"mailId"`
	StartTime int64  `json:"startTime"`
}

type call = mgp.OperationCall

func prepare[P any](raw json.RawMessage, valid func(P) bool, do func(P) call) (call, error) {
	p, err := mgp.Params[P](raw)
	if err != nil {
		return nil, err
	}
	if valid != nil && !valid(p) {
		return nil, mgp.ErrInvalidParams
	}
	return do(p), nil
}

// Prepare 按操作与参数选择调用的客户端函数。
func (Game) Prepare(c *mgp.Client, op string, raw json.RawMessage) (mgp.OperationCall, error) {
	g := New(c)
	switch op {
	case OpGiftSend:
		return prepare(raw, nil, func(p GiftSend) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SendGift(ctx, pid, p, opt)
			}
		})
	case OpGiftRevoke:
		return prepare(raw, nil, func(p GiftRevoke) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.RevokeGifts(ctx, pid, p, opt)
			}
		})
	case OpIdolCardGrantAll:
		return prepare(raw, nil, func(p MessageParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.GrantAllIdolCards(ctx, pid, p.Message, opt)
			}
		})
	case OpSupportGrantAll:
		return prepare(raw, nil, func(p MessageParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.GrantAllSupportCards(ctx, pid, p.Message, opt)
			}
		})
	case OpJewelAdjust:
		return prepare(raw, nil, func(p JewelParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.AdjustJewel(ctx, pid, p.Free, p.Paid, opt)
			}
		})
	case OpItemAdjust:
		return prepare(raw, nil, func(p ItemParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.AdjustItem(ctx, pid, p.ItemID, p.Quantity, opt)
			}
		})
	case OpAPRefill:
		return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
			return g.RefillActionPoint(ctx, pid, opt)
		}, nil
	case OpExpAdd:
		return prepare(raw, nil, func(p ExpParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.AddExp(ctx, pid, p.Exp, opt)
			}
		})
	case OpPlayerKick:
		return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
			return g.Kick(ctx, pid, opt)
		}, nil
	case OpPlayerBan:
		return prepare(raw, nil, func(p BanParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.Ban(ctx, pid, p.Until, p.Permanent, p.Reason, opt)
			}
		})
	case OpPlayerUnban:
		return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
			return g.Unban(ctx, pid, opt)
		}, nil
	case OpPlayerPassword:
		return prepare(raw, nil, func(p PasswordParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetPassword(ctx, pid, p.Password, opt)
			}
		})
	case OpPlayerRename:
		return prepare(raw, nil, func(p NameParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.Rename(ctx, pid, p.Name, opt)
			}
		})
	case OpSupportRental:
		return prepare(raw, nil, func(p SupportCardParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetRentalSupportCard(ctx, pid, p.SupportCardID, opt)
			}
		})
	case OpMemoryRental:
		return prepare(raw, nil, func(p MemoryParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetRentalMemory(ctx, pid, p.MemoryID, opt)
			}
		})
	case OpPvpSetRate:
		return prepare(raw, nil, func(p RateParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetPvpRate(ctx, pid, p.Rate, opt)
			}
		})
	case OpPvpResetDaily:
		return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
			return g.ResetPvpDaily(ctx, pid, opt)
		}, nil
	case OpSeminarClear:
		return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
			return g.ClearSeminar(ctx, pid, opt)
		}, nil
	case OpSeminarReset:
		return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
			return g.ResetSeminar(ctx, pid, opt)
		}, nil
	case OpArchiveExport:
		return func(ctx context.Context, pid string, _ mgp.OperationOptions) (proto.Message, error) {
			return g.ExportArchive(ctx, pid)
		}, nil
	case OpArchiveBackup:
		return prepare(raw, nil, func(p NoteParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.Backup(ctx, pid, p.Note, opt)
			}
		})
	case OpArchiveRestore:
		return prepare(raw, func(p RestoreParams) bool { return p.BackupID > 0 }, func(p RestoreParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.Restore(ctx, pid, p.BackupID, opt)
			}
		})
	case OpMailSend:
		return prepare(raw, func(p MailSendParams) bool { return p.MailID != "" && p.StartTime >= 0 }, func(p MailSendParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SendMail(ctx, p.MailID, p.StartTime, opt)
			}
		})
	case OpMailRevoke:
		return prepare(raw, func(p MailParams) bool { return p.MailID != "" }, func(p MailParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.RevokeMail(ctx, p.MailID, opt)
			}
		})
	case OpMailCancel:
		return prepare(raw, func(p MailParams) bool { return p.MailID != "" }, func(p MailParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.CancelMail(ctx, p.MailID, opt)
			}
		})
	case OpPayPriceSet:
		return prepare(raw, func(p PayPriceParams) bool { return p.ID != "" && p.Price > 0 }, func(p PayPriceParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetPayPrice(ctx, p.ID, p.Price, opt)
			}
		})
	case OpPayPriceClear:
		return prepare(raw, func(p PayPriceParams) bool { return p.ID != "" }, func(p PayPriceParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.ClearPayPrice(ctx, p.ID, opt)
			}
		})
	case OpMaintenance:
		return prepare(raw, nil, func(p MaintenanceParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetMaintenance(ctx, p.Enabled, p.Whitelist, opt)
			}
		})
	}
	return nil, mgp.ErrUnknownOperation
}

// Names 玩家当前的昵称。
func (Game) Names(ctx context.Context, c *mgp.Client, pids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(pids) == 0 {
		return out, nil
	}
	page, err := New(c).Players(ctx, PlayerFilter{PIDs: pids}, "", int32(len(pids)))
	if err != nil {
		return nil, err
	}
	for _, p := range page.Items {
		out[p.Pid] = p.Name
	}
	return out, nil
}

// PlayerByPassport 通行证用户在这台服务器上的号（头像为偶像卡 id）。
func (Game) PlayerByPassport(ctx context.Context, c *mgp.Client, uid string) (*mgp.Player, error) {
	p, err := New(c).PlayerByPassport(ctx, uid)
	if err != nil {
		return nil, err
	}
	return PlayerSummary(p), nil
}

// PlayerSummary 玩家条目的摘要。
func PlayerSummary(p *gk.Player) *mgp.Player {
	return &mgp.Player{
		PID:       p.GetPid(),
		DisplayID: p.GetDisplayId(),
		Account:   p.GetAccount(),
		Name:      p.GetName(),
		Level:     int(p.GetLevel()),
		Avatar:    p.GetAvatarIdolCardId(),
	}
}

// Kick 把玩家踢下线。
func (Game) Kick(ctx context.Context, c *mgp.Client, pid string, opt mgp.OperationOptions) error {
	_, err := New(c).Kick(ctx, pid, opt)
	return err
}

var _ mgp.BackupRecorder = Game{}

// BackupIDs 操作产生的存档备份（备份，以及回档前自动留的备份），记到 GM 记录上。
func (Game) BackupIDs(results []proto.Message) []string {
	var out []string
	for _, r := range results {
		switch r := r.(type) {
		case *gk.Backup:
			out = append(out, strconv.FormatInt(int64(r.GetId()), 10))
		case *gk.RestoreResult:
			if id := r.GetKept().GetId(); id > 0 {
				out = append(out, strconv.FormatInt(int64(id), 10))
			}
		}
	}
	return out
}

// ---------------- 配置文档 ----------------

var _ mgp.ConfigEditor = Game{}

// configDocs 可以在 Momoko 里编辑的配置文档（游戏服务端的数据文件）。
var configDocs = []struct {
	doc  mgp.ConfigDoc
	file ConfigFile
}{
	{mgp.ConfigDoc{ID: "gasha", Title: "卡池"}, ConfigGasha},
	{mgp.ConfigDoc{ID: "notice", Title: "公告"}, ConfigNotice},
	{mgp.ConfigDoc{ID: "pvpRate", Title: "竞赛"}, ConfigPvpRate},
	{mgp.ConfigDoc{ID: "home", Title: "活动日程"}, ConfigHome},
	{mgp.ConfigDoc{ID: "research", Title: "研究活动"}, ConfigResearch},
	{mgp.ConfigDoc{ID: "storyEvent", Title: "剧情活动"}, ConfigStoryEvent},
	{mgp.ConfigDoc{ID: "loginBonus", Title: "登录奖励"}, ConfigLoginBonus},
}

func configFile(id string) (ConfigFile, error) {
	for _, d := range configDocs {
		if d.doc.ID == id {
			return d.file, nil
		}
	}
	return "", mgp.ErrUnknownConfig
}

func (Game) ConfigDocs() []mgp.ConfigDoc {
	out := make([]mgp.ConfigDoc, 0, len(configDocs))
	for _, d := range configDocs {
		out = append(out, d.doc)
	}
	return out
}

func (Game) ReadConfig(ctx context.Context, c *mgp.Client, id string) (*mgp.ConfigDocument, error) {
	file, err := configFile(id)
	if err != nil {
		return nil, err
	}
	doc, err := New(c).Config(ctx, file)
	if err != nil {
		return nil, err
	}
	return &mgp.ConfigDocument{File: doc.File, Revision: doc.Revision, Content: doc.Content}, nil
}

func (Game) PublishConfig(ctx context.Context, c *mgp.Client, id string, content json.RawMessage, revision, comment string, opt mgp.OperationOptions) (*mgp.ConfigResult, error) {
	file, err := configFile(id)
	if err != nil {
		return nil, err
	}
	r, err := New(c).PublishConfig(ctx, file, content, revision, comment, opt)
	if err != nil {
		return nil, err
	}
	return &mgp.ConfigResult{Valid: r.Valid, Error: r.Error, Revision: r.Revision}, nil
}
