package azurpromilia

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"google.golang.org/protobuf/proto"

	az "momoko/api/gen/v1/azurpromilia"
	"momoko/pkg/mgp"
)

// Game 是蓝色星原给 Momoko 的 GM 适配（mgp.Game）。
type Game struct{}

var _ mgp.Game = Game{}

func (Game) ID() string { return ID }

// 蓝色星原的 GM 操作。
const (
	OpItemAdjust     = "item.adjust"
	OpPlayerMail     = "player.mail"
	OpPlayerKick     = "player.kick"
	OpPlayerBan      = "player.ban"
	OpPlayerUnban    = "player.unban"
	OpPlayerPassword = "player.password"
	OpPlayerRename   = "player.rename"
	OpPlayerGM       = "player.gm"
	OpHeroSet        = "hero.set"
	OpPetSet         = "pet.set"
	OpMailSend       = "mail.send"
	OpMailRevoke     = "mail.revoke"
	OpCodeCreate     = "code.create"
	OpCodeDisable    = "code.disable"
	OpCodeEnable     = "code.enable"
	OpPayPriceSet    = "pay.price.set"
	OpPayPriceClear  = "pay.price.clear"
)

// operations 蓝色星原的全部 GM 操作（展示顺序）；SelfService 为可以开放给玩家自助的。
var operations = []mgp.Operation{
	{ID: OpPlayerMail, Title: "发送邮件（含附件）", Group: "发放", Risk: mgp.RiskMedium, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpItemAdjust, Title: "调整道具与货币", Group: "资源", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerKick, Title: "强制下线", Group: "账号", Risk: mgp.RiskLow, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerBan, Title: "封禁", Group: "账号", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerUnban, Title: "解封", Group: "账号", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerPassword, Title: "重置登录密码", Group: "账号", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers, SelfService: true},
	{ID: OpPlayerRename, Title: "改昵称", Group: "账号", Risk: mgp.RiskLow, Target: mgp.TargetPlayer, SelfService: true},
	{ID: OpPlayerGM, Title: "GM 命令权限", Group: "账号", Risk: mgp.RiskHigh, Target: mgp.TargetPlayers},
	{ID: OpHeroSet, Title: "修改角色", Group: "养成", Risk: mgp.RiskHigh, Target: mgp.TargetPlayer},
	{ID: OpPetSet, Title: "修改奇波", Group: "养成", Risk: mgp.RiskHigh, Target: mgp.TargetPlayer},
	{ID: OpMailSend, Title: "邮件补偿", Group: "运营", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpMailRevoke, Title: "撤回邮件", Group: "运营", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpCodeCreate, Title: "新建兑换码", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpCodeDisable, Title: "停用兑换码", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpCodeEnable, Title: "恢复兑换码", Group: "运营", Risk: mgp.RiskMedium, Target: mgp.TargetServer},
	{ID: OpPayPriceSet, Title: "设置付费商品价格", Group: "支付", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
	{ID: OpPayPriceClear, Title: "清除付费商品价格", Group: "支付", Risk: mgp.RiskHigh, Target: mgp.TargetServer},
}

func (Game) Operations() []mgp.Operation { return operations }

// 操作参数（记入 GM 记录，审批时按它重放）。

type ItemsParams struct {
	Grant []*az.Reward `json:"grant"`
	Take  []*az.Reward `json:"take"`
}

type BanParams struct {
	Until  int64  `json:"until"`
	Reason string `json:"reason"`
}

type PasswordParams struct {
	Password string `json:"password"`
}

type NameParams struct {
	Name string `json:"name"`
}

type GMParams struct {
	Enabled *bool `json:"enabled"`
}

type HeroParams struct {
	Seq  int32    `json:"seq"`
	Edit HeroEdit `json:"edit"`
}

type PetParams struct {
	GUID int32   `json:"guid"`
	Edit PetEdit `json:"edit"`
}

type MailParams struct {
	Mail Mail `json:"mail"`
}

// SendMailParams 邮件补偿：Target 为 all（全服）或 players（PIDs）；StartAt / EndAt 为 Unix 毫秒（0 为立即 / 不限）。
type SendMailParams struct {
	Target  string   `json:"target"`
	PIDs    []string `json:"pids"`
	Mail    Mail     `json:"mail"`
	StartAt int64    `json:"startAt"`
	EndAt   int64    `json:"endAt"`
}

type IDParams struct {
	ID string `json:"id"`
}

type PayPriceParams struct {
	ID    int32 `json:"id"`
	Price int64 `json:"price"`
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

// Prepare 按操作与参数选择调用的客户端函数。
func (Game) Prepare(c *mgp.Client, op string, raw json.RawMessage) (mgp.OperationCall, error) {
	g := New(c)
	switch op {
	case OpItemAdjust:
		return prepare(raw, func(p ItemsParams) bool { return len(p.Grant)+len(p.Take) > 0 }, func(p ItemsParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.AdjustItems(ctx, pid, p.Grant, p.Take, opt)
			}
		})
	case OpPlayerMail:
		return prepare(raw, func(p MailParams) bool { return validMail(p.Mail) }, func(p MailParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.Mail(ctx, pid, p.Mail, opt)
			}
		})
	case OpPlayerKick:
		return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
			return g.Kick(ctx, pid, opt)
		}, nil
	case OpPlayerBan:
		return prepare(raw, nil, func(p BanParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.Ban(ctx, pid, p.Until, p.Reason, opt)
			}
		})
	case OpPlayerUnban:
		return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
			return g.Unban(ctx, pid, opt)
		}, nil
	case OpPlayerPassword:
		return prepare(raw, func(p PasswordParams) bool { return p.Password != "" }, func(p PasswordParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.ResetPassword(ctx, pid, p.Password, opt)
			}
		})
	case OpPlayerRename:
		return prepare(raw, func(p NameParams) bool { return strings.TrimSpace(p.Name) != "" }, func(p NameParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.Rename(ctx, pid, p.Name, opt)
			}
		})
	case OpPlayerGM:
		return prepare(raw, func(p GMParams) bool { return p.Enabled != nil }, func(p GMParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetGM(ctx, pid, *p.Enabled, opt)
			}
		})
	case OpHeroSet:
		return prepare(raw, nil, func(p HeroParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetHero(ctx, pid, p.Seq, p.Edit, opt)
			}
		})
	case OpPetSet:
		return prepare(raw, nil, func(p PetParams) call {
			return func(ctx context.Context, pid string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetPet(ctx, pid, p.GUID, p.Edit, opt)
			}
		})
	case OpMailSend:
		return prepare(raw, func(p SendMailParams) bool {
			return validMail(p.Mail) && (p.Target == "all" || p.Target == "players" && len(p.PIDs) > 0)
		}, func(p SendMailParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SendMail(ctx, p.Target, p.PIDs, p.Mail, p.StartAt, p.EndAt, opt)
			}
		})
	case OpMailRevoke:
		return prepare(raw, func(p IDParams) bool { return p.ID != "" }, func(p IDParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.RevokeMail(ctx, p.ID, opt)
			}
		})
	case OpCodeCreate:
		return prepare(raw, func(p CodesInput) bool {
			return strings.TrimSpace(p.Name) != "" && validMail(p.Mail) && (len(p.Codes) > 0 || p.Count > 0)
		}, func(p CodesInput) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.CreateCodes(ctx, p, opt)
			}
		})
	case OpPayPriceSet:
		return prepare(raw, func(p PayPriceParams) bool { return p.ID > 0 && p.Price > 0 }, func(p PayPriceParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetPayPrice(ctx, p.ID, p.Price, opt)
			}
		})
	case OpPayPriceClear:
		return prepare(raw, func(p PayPriceParams) bool { return p.ID > 0 }, func(p PayPriceParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.ClearPayPrice(ctx, p.ID, opt)
			}
		})
	case OpCodeDisable, OpCodeEnable:
		return prepare(raw, func(p IDParams) bool { return p.ID != "" }, func(p IDParams) call {
			return func(ctx context.Context, _ string, opt mgp.OperationOptions) (proto.Message, error) {
				return g.SetCodeBatchDisabled(ctx, p.ID, op == OpCodeDisable, opt)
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
	for _, p := range page.GetItems() {
		out[p.GetPid()] = p.GetName()
	}
	return out, nil
}

// PlayerByPassport 通行证用户在这台服务器上的号。
func (Game) PlayerByPassport(ctx context.Context, c *mgp.Client, uid string) (*mgp.Player, error) {
	p, err := New(c).PlayerByPassport(ctx, uid)
	if err != nil {
		return nil, err
	}
	return PlayerSummary(p), nil
}

// PlayerSummary 玩家条目的摘要；头像为「名片头像部件:性别」（如 10102:2，前端按它取头像），创角前为空。
func PlayerSummary(p *az.Player) *mgp.Player {
	avatar := ""
	if p.GetSex() != 0 {
		avatar = strconv.Itoa(int(p.GetHead())) + ":" + strconv.Itoa(int(p.GetSex()))
	}
	return &mgp.Player{
		PID:       p.GetPid(),
		DisplayID: p.GetDisplayId(),
		Account:   p.GetAccount(),
		Name:      p.GetName(),
		Level:     int(p.GetLevel()),
		Avatar:    avatar,
	}
}

// Kick 把玩家踢下线。
func (Game) Kick(ctx context.Context, c *mgp.Client, pid string, opt mgp.OperationOptions) error {
	_, err := New(c).Kick(ctx, pid, opt)
	return err
}
