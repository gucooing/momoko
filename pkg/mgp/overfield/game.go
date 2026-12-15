package overfield

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"google.golang.org/protobuf/proto"

	of "momoko/api/gen/v1/overfield"
	"momoko/pkg/mgp"
)

// Game 是开放空间给 Momoko 的 GM 适配（mgp.Game）。
type Game struct{}

var _ mgp.Game = Game{}

func (Game) ID() string { return ID }

// 开放空间的 GM 操作。
const (
	OpPlayerMail          = "player.mail"
	OpPlayerKick          = "player.kick"
	OpPlayerForbid        = "player.forbid"
	OpPlayerUnforbid      = "player.unforbid"
	OpPlayerFreeze        = "player.freeze"
	OpPlayerSpeech        = "player.speech.recycle"
	OpItemsCharacter      = "player.items.character"
	OpItemsEquip          = "player.items.equip"
	OpItemsOutfit         = "player.items.outfit"
	OpItemsCurrency       = "player.items.currency"
	OpItemsMaterial       = "player.items.material"
	OpItemsLife           = "player.items.life"
	OpItemsFurniture      = "player.items.furniture"
	OpItemsCollection     = "player.items.collection"
	OpItemsPet            = "player.items.pet"
	OpItemsCard           = "player.items.card"
	OpItemsUnlock         = "player.items.unlock"
	OpPlayerBuff          = "player.buff"
	OpPlayerTags          = "player.tags"
	OpPlayerTimeOffset    = "player.timeOffset"
	OpPlayerConditions    = "player.conditions"
	OpPlayerQuestionnaire = "player.questionnaire.submit"
	OpMailSend            = "mail.send"
	OpCodeCreate          = "code.create"
	OpCodeDisable         = "code.disable"
	OpCodeEnable          = "code.enable"
	OpNoticeRollSet       = "notice.roll.set"
	OpNoticeRollSend      = "notice.roll.send"
	OpNoticeRollDelete    = "notice.roll.delete"
	OpChatSystem          = "chat.system"
	OpChatRecommend       = "chat.recommend"
	OpModuleClose         = "module.close"
	OpModuleOpen          = "module.open"
	OpClientHotfix        = "client.hotfix"
	OpQuestionnaireSet    = "questionnaire.set"
	OpQuestionnaireDelete = "questionnaire.delete"
	OpPayOrderConfirm     = "pay.order.confirm"
	OpPayOrderClose       = "pay.order.close"
	OpPhotoAudit          = "photo.audit"
	OpActivityProgress    = "activity.progress"
	OpActivityKoi         = "activity.koi"
)

// operations 开放空间的全部 GM 操作（展示顺序）；SelfService 为可以开放给玩家自助的。
var operations = []mgp.Operation{
	{ID: OpPlayerMail, Title: "发送邮件（含附件）", Group: "发放", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerBuff, Title: "添加增益效果", Group: "发放", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsCharacter, Title: "获取角色", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsEquip, Title: "获取装备", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsOutfit, Title: "获取时装与外观", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsCurrency, Title: "获取货币与经验", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsMaterial, Title: "获取材料与道具", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsLife, Title: "获取料理与配方", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsFurniture, Title: "获取家具", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsCollection, Title: "获取收集品", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsPet, Title: "获取宠物", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsCard, Title: "获取月卡与通行证卡", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemsUnlock, Title: "解锁功能与能力", Group: "获取物品", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerKick, Title: "强制下线", Group: "账号", Risk: mgp.RiskLow, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerForbid, Title: "限制（禁言、加好友、上排行）", Group: "账号", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerUnforbid, Title: "解除限制", Group: "账号", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerFreeze, Title: "冻结操作（输入校验码后解除）", Group: "账号", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers},
	{ID: OpPlayerSpeech, Title: "撤回发言", Group: "账号", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerTags, Title: "玩家标签", Group: "账号", Risk: mgp.RiskHigh, Target: mgp.TargetPlayer},
	{ID: OpPlayerTimeOffset, Title: "玩家时间偏移", Group: "玩法", Risk: mgp.RiskHigh, Target: mgp.TargetPlayer},
	{ID: OpPlayerConditions, Title: "上报任务与成就进度", Group: "玩法", Risk: mgp.RiskHigh, Target: mgp.TargetPlayer},
	{ID: OpPlayerQuestionnaire, Title: "记为已提交问卷", Group: "运营", Risk: mgp.RiskLow, Target: mgp.TargetPlayers},
	{ID: OpMailSend, Title: "邮件补偿", Group: "运营", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpCodeCreate, Title: "新建兑换码", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpCodeDisable, Title: "停用兑换码", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpCodeEnable, Title: "恢复兑换码", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpNoticeRollSet, Title: "设置定时滚动公告", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpNoticeRollSend, Title: "立即发送滚动公告", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpNoticeRollDelete, Title: "删除定时滚动公告", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpChatSystem, Title: "发送系统消息", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpChatRecommend, Title: "设置推荐频道", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpModuleClose, Title: "关闭功能", Group: "运营", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpModuleOpen, Title: "开放功能", Group: "运营", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpClientHotfix, Title: "推送客户端热修", Group: "运营", Risk: mgp.RiskDanger, Target: mgp.TargetServer},
	{ID: OpQuestionnaireSet, Title: "发布问卷", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpQuestionnaireDelete, Title: "撤下问卷", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpPhotoAudit, Title: "照片审核", Group: "运营", Risk: mgp.RiskLow, Target: mgp.TargetServer},
	{ID: OpActivityProgress, Title: "设置活动全服进度", Group: "活动", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpActivityKoi, Title: "锦鲤开奖", Group: "活动", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpPayOrderConfirm, Title: "确认订单已付款（补单）", Group: "支付", Risk: mgp.RiskDanger, Target: mgp.TargetServer},
	{ID: OpPayOrderClose, Title: "关闭订单", Group: "支付", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
}

func (Game) Operations() []mgp.Operation { return operations }

// itemTypes 各「获取物品」操作可以发放的物品种类（of.Item 的 type）。
var itemTypes = map[string][]string{
	OpItemsCharacter: {"Card", "Fragment", "CharacterBadge"},
	OpItemsEquip:     {"Weapon", "Armor", "Poster", "Inscription"},
	OpItemsOutfit:    {"Fashion", "Umbrella", "Badge", "Head", "AvatarFrame", "Pendant", "PhoneCase", "WallPaper", "Expression"},
	OpItemsCurrency:  {"Currency", "PlayerExp"},
	OpItemsMaterial: {
		"Material", "StrengthStone", "ExpBook", "DyeStuff", "MoonStone", "Vitality", "Energy", "Agentia", "TeleportKey", "IntimacyGift", "Item", "Gift",
	},
	OpItemsLife:       {"Food", "Fish", "Recipe", "Baitbox"},
	OpItemsFurniture:  {"Furniture"},
	OpItemsCollection: {"Collection", "MusicNote", "TreasureMap"},
	OpItemsPet:        {"Pet", "Catcher", "PetMmaterials", "PetGrid"},
	OpItemsCard:       {"MonthlyCard", "BattlePassCard", "MonthlyGiftCard", "BattlePassGiftCard"},
	OpItemsUnlock:     {"UnlockItem", "UnlockAbilityItem", "AbilityItem"},
}

// 操作参数（记入 GM 记录，审批时按它重放）。

type MailParams struct {
	Mail Mail `json:"mail"`
}

// ItemsParams 获取物品：Types 为其中要发放的种类（须属于这个操作，为空是它的全部种类）；All 时这些种类的全部物品都补到最大数量，
// 否则发放 Items。
type ItemsParams struct {
	Types []string      `json:"types"`
	All   bool          `json:"all"`
	Items []*of.ItemNum `json:"items"`
}

// ForbidParams Type 为 of.Forbidden 的 type；Until 为 Unix 毫秒，0 为永久。
type ForbidParams struct {
	Type   int32  `json:"type"`
	Until  int64  `json:"until"`
	Reason string `json:"reason"`
}

type TypeParams struct {
	Type int32 `json:"type"`
}

type BuffParams struct {
	System  int32  `json:"system"`
	ID      uint32 `json:"id"`
	Seconds int64  `json:"seconds"`
}

type TagsParams struct {
	Tags *uint32 `json:"tags"`
}

type TimeOffsetParams struct {
	Offset int64 `json:"offset"`
}

type ConditionsParams struct {
	Events []ConditionEvent `json:"events"`
}

type QuestionnaireSubmitParams struct {
	ID    uint32 `json:"id"`
	Valid bool   `json:"valid"`
}

// SendMailParams 邮件补偿：Target 为 all（全服）或 players（PIDs）。
type SendMailParams struct {
	Target string   `json:"target"`
	PIDs   []string `json:"pids"`
	Mail   Mail     `json:"mail"`
}

type CodeParams struct {
	Code string `json:"code"`
}

type TextParams struct {
	Text string `json:"text"`
}

type IDParams struct {
	ID uint32 `json:"id"`
}

type RecommendParams struct {
	Channels []RecommendChannel `json:"channels"`
}

type ModuleParams struct {
	Module uint32   `json:"module"`
	IDs    []uint32 `json:"ids"`
}

type HotfixParams struct {
	URL  string   `json:"url"`
	PIDs []string `json:"pids"`
}

type OrderParams struct {
	OrderID string `json:"orderId"`
}

type PhotoAuditParams struct {
	Code string `json:"code"`
	Pass *bool  `json:"pass"`
}

type ActivityProgressParams struct {
	ID       uint32 `json:"id"`
	Progress int64  `json:"progress"`
}

type KoiParams struct {
	ID      uint32        `json:"id"`
	Winners int32         `json:"winners"`
	Items   []*of.ItemNum `json:"items"`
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

func validMail(m Mail) bool { return strings.TrimSpace(m.Title) != "" }

func validItems(items []*of.ItemNum) bool {
	for _, it := range items {
		if it.GetId() <= 0 || it.GetNum() <= 0 {
			return false
		}
	}
	return true
}

func validModule(m uint32) bool { return m >= 1 && m <= 8 }

// player 对玩家的调用。
func player(do func(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error)) call {
	return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
		return do(ctx, pid, opt)
	}
}

// server 作用于服务器的调用（pid 为空）。
func server(do func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error)) call {
	return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
		return do(ctx, opt)
	}
}

// prepareItems 获取物品：只能发放这个操作的种类。
func prepareItems(g *Client, types []string, raw json.RawMessage) (call, error) {
	return prepare(raw, func(p ItemsParams) bool {
		for _, t := range p.Types {
			if !slices.Contains(types, t) {
				return false
			}
		}
		return p.All == (len(p.Items) == 0) && validItems(p.Items)
	}, func(p ItemsParams) call {
		if len(p.Types) > 0 {
			types = p.Types
		}
		return player(func(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
			return g.GrantItems(ctx, pid, types, p.All, p.Items, opt)
		})
	})
}

// Prepare 按操作与参数选择调用的客户端函数。
func (Game) Prepare(c *mgp.Client, op string, raw json.RawMessage) (mgp.OperationCall, error) {
	g := New(c)
	if types, ok := itemTypes[op]; ok {
		return prepareItems(g, types, raw)
	}
	switch op {
	case OpPlayerMail:
		return prepare(raw, func(p MailParams) bool { return validMail(p.Mail) && validItems(p.Mail.Items) }, func(p MailParams) call {
			return player(func(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.Mail(ctx, pid, p.Mail, opt)
			})
		})
	case OpPlayerBuff:
		return prepare(raw, func(p BuffParams) bool { return (p.System == 1 || p.System == 2) && p.ID > 0 && p.Seconds > 0 }, func(p BuffParams) call {
			return player(func(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.AddBuff(ctx, pid, p.System, p.ID, p.Seconds, opt)
			})
		})
	case OpPlayerKick:
		return player(g.Kick), nil
	case OpPlayerForbid:
		return prepare(raw, func(p ForbidParams) bool { return p.Type >= 0 && p.Type <= 5 && p.Until >= 0 }, func(p ForbidParams) call {
			return player(func(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.Forbid(ctx, pid, p.Type, p.Until, p.Reason, opt)
			})
		})
	case OpPlayerUnforbid:
		return prepare(raw, func(p TypeParams) bool { return p.Type >= 0 && p.Type <= 5 }, func(p TypeParams) call {
			return player(func(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.Unforbid(ctx, pid, p.Type, opt)
			})
		})
	case OpPlayerFreeze:
		return player(g.Freeze), nil
	case OpPlayerSpeech:
		return player(g.RecycleSpeech), nil
	case OpPlayerTags:
		return prepare(raw, func(p TagsParams) bool { return p.Tags != nil }, func(p TagsParams) call {
			return player(func(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.SetTags(ctx, pid, *p.Tags, opt)
			})
		})
	case OpPlayerTimeOffset:
		return prepare(raw, nil, func(p TimeOffsetParams) call {
			return player(func(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.SetTimeOffset(ctx, pid, p.Offset, opt)
			})
		})
	case OpPlayerConditions:
		return prepare(raw, func(p ConditionsParams) bool { return len(p.Events) > 0 }, func(p ConditionsParams) call {
			return player(func(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.ReportConditions(ctx, pid, p.Events, opt)
			})
		})
	case OpPlayerQuestionnaire:
		return prepare(raw, func(p QuestionnaireSubmitParams) bool { return p.ID > 0 }, func(p QuestionnaireSubmitParams) call {
			return player(func(ctx context.Context, pid string, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.SubmitQuestionnaire(ctx, pid, p.ID, p.Valid, opt)
			})
		})
	case OpMailSend:
		return prepare(raw, func(p SendMailParams) bool {
			return validMail(p.Mail) && validItems(p.Mail.Items) && (p.Target == "all" || p.Target == "players" && len(p.PIDs) > 0)
		}, func(p SendMailParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.SendMail(ctx, p.Target, p.PIDs, p.Mail, opt)
			})
		})
	case OpCodeCreate:
		return prepare(raw, func(p CodesInput) bool {
			return len(p.Items) > 0 && validItems(p.Items) && (len(p.Codes) > 0 || p.Count > 0 && p.Length >= 6)
		}, func(p CodesInput) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.CreateCodes(ctx, p, opt)
			})
		})
	case OpCodeDisable, OpCodeEnable:
		return prepare(raw, func(p CodeParams) bool { return strings.TrimSpace(p.Code) != "" }, func(p CodeParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.SetCodeDisabled(ctx, p.Code, op == OpCodeDisable, opt)
			})
		})
	case OpNoticeRollSet:
		return prepare(raw, func(p RollNotice) bool { return p.ID > 0 && strings.TrimSpace(p.Text) != "" && p.IntervalSeconds >= 0 }, func(p RollNotice) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.SetRollNotice(ctx, p, opt)
			})
		})
	case OpNoticeRollSend, OpChatSystem:
		return prepare(raw, func(p TextParams) bool { return strings.TrimSpace(p.Text) != "" }, func(p TextParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				if op == OpChatSystem {
					return g.SendSystemChat(ctx, p.Text, opt)
				}
				return g.SendRollNotice(ctx, p.Text, opt)
			})
		})
	case OpNoticeRollDelete, OpQuestionnaireDelete:
		return prepare(raw, func(p IDParams) bool { return p.ID > 0 }, func(p IDParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				if op == OpQuestionnaireDelete {
					return g.DeleteQuestionnaire(ctx, p.ID, opt)
				}
				return g.DeleteRollNotice(ctx, p.ID, opt)
			})
		})
	case OpChatRecommend:
		return prepare(raw, func(p RecommendParams) bool {
			for _, c := range p.Channels {
				if c.Channel == 0 {
					return false
				}
			}
			return true
		}, func(p RecommendParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.SetRecommendChannels(ctx, p.Channels, opt)
			})
		})
	case OpModuleClose, OpModuleOpen:
		return prepare(raw, func(p ModuleParams) bool {
			if !validModule(p.Module) {
				return false
			}
			return op == OpModuleOpen || (p.Module <= 2) == (len(p.IDs) > 0)
		}, func(p ModuleParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.SetModule(ctx, p.Module, p.IDs, op == OpModuleClose, opt)
			})
		})
	case OpClientHotfix:
		return prepare(raw, func(p HotfixParams) bool { return strings.TrimSpace(p.URL) != "" }, func(p HotfixParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.PushHotfix(ctx, p.URL, p.PIDs, opt)
			})
		})
	case OpQuestionnaireSet:
		return prepare(raw, func(p Questionnaire) bool { return p.ID > 0 && strings.TrimSpace(p.URL) != "" }, func(p Questionnaire) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.SetQuestionnaire(ctx, p, opt)
			})
		})
	case OpPayOrderConfirm, OpPayOrderClose:
		return prepare(raw, func(p OrderParams) bool { return strings.TrimSpace(p.OrderID) != "" }, func(p OrderParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				if op == OpPayOrderConfirm {
					return g.ConfirmPayOrder(ctx, p.OrderID, opt)
				}
				return g.ClosePayOrder(ctx, p.OrderID, opt)
			})
		})
	case OpPhotoAudit:
		return prepare(raw, func(p PhotoAuditParams) bool { return strings.TrimSpace(p.Code) != "" && p.Pass != nil }, func(p PhotoAuditParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.AuditPhoto(ctx, p.Code, *p.Pass, opt)
			})
		})
	case OpActivityProgress:
		return prepare(raw, func(p ActivityProgressParams) bool { return p.ID > 0 && p.Progress >= 0 }, func(p ActivityProgressParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.SetActivityProgress(ctx, p.ID, p.Progress, opt)
			})
		})
	case OpActivityKoi:
		return prepare(raw, func(p KoiParams) bool { return p.ID > 0 && p.Winners > 0 && len(p.Items) > 0 && validItems(p.Items) }, func(p KoiParams) call {
			return server(func(ctx context.Context, opt mgp.OperationOptions) (*of.OperationData, error) {
				return g.DrawKoi(ctx, p.ID, p.Winners, p.Items, opt)
			})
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
	page, err := New(c).Players(ctx, PlayerFilter{PIDs: pids}, "", int32(min(len(pids), 100)))
	if err != nil {
		return nil, err
	}
	for _, p := range page.GetItems() {
		out[p.GetPid()] = p.GetName()
	}
	return out, nil
}

// PassportOf 玩家属于的通行证用户 id（玩家条目的 passportUid）。
func (Game) PassportOf(ctx context.Context, c *mgp.Client, pid string) (string, error) {
	p, err := New(c).Player(ctx, pid)
	if err != nil {
		return "", err
	}
	return p.GetPlayer().GetPassportUid(), nil
}

// PlayerByPassport 通行证用户在这台服务器上的号。
func (Game) PlayerByPassport(ctx context.Context, c *mgp.Client, uid string) (*mgp.Player, error) {
	p, err := New(c).PlayerByPassport(ctx, uid)
	if err != nil {
		return nil, err
	}
	return PlayerSummary(p), nil
}

// PlayerSummary 玩家条目的摘要；头像为个人信息的 head（没有建角色时为空）。
func PlayerSummary(p *of.Player) *mgp.Player {
	avatar := ""
	if p.GetHead() != 0 {
		avatar = strconv.Itoa(int(p.GetHead()))
	}
	return &mgp.Player{
		PID:       p.GetPid(),
		DisplayID: p.GetPid(),
		Account:   p.GetAccount(),
		Name:      p.GetName(),
		Level:     int(p.GetLevel()),
		Avatar:    avatar,
	}
}

// Kick 踢下线：游戏作废这个号的登录凭据，在线的下线；不在线也成功。
func (Game) Kick(ctx context.Context, c *mgp.Client, pid string, opt mgp.OperationOptions) error {
	_, err := New(c).Kick(ctx, pid, opt)
	return err
}
