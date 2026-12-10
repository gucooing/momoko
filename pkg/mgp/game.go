package mgp

import (
	"context"
	"encoding/json"
	"errors"

	"google.golang.org/protobuf/proto"
)

// Game 是一款游戏给 Momoko 的 GM 适配，在 pkg/mgp/<游戏> 里实现：这款游戏有哪些 GM 操作、操作参数怎么变成对游戏服务端的
// 调用、怎么按通行证用户找到他的号、怎么查玩家昵称。Momoko 的 GM 执行、审批重放、玩家自助与通行证都只经过它和游戏打交道；
// 各游戏不同的数据与功能（玩家详情、邮件、配置……）由各游戏自己的接口直接调用 pkg/mgp/<游戏> 的客户端。
type Game interface {
	// ID 游戏 id（与 game_servers.game 相同）。
	ID() string
	// Operations 这款游戏的全部 GM 操作（展示顺序）。
	Operations() []Operation
	// Prepare 把一次操作的参数（GM 记录里保存的 JSON）变成对游戏服务端的调用；操作不存在为 ErrUnknownOperation，
	// 参数不合法为 ErrInvalidParams。
	Prepare(c *Client, op string, params json.RawMessage) (OperationCall, error)
	// Names 玩家当前的昵称（GM 记录用）。
	Names(ctx context.Context, c *Client, pids []string) (map[string]string, error)
	// PlayerByPassport 通行证用户在这台服务器上的号；还没进过游戏时错误码为 CodePlayerNotFound。
	PlayerByPassport(ctx context.Context, c *Client, uid string) (*Player, error)
	// PassportOf 玩家属于的通行证用户 id（不是用通行证登录建的号为空）；没有这个玩家时错误码为 CodePlayerNotFound。
	PassportOf(ctx context.Context, c *Client, pid string) (string, error)
	// Kick 踢下线：游戏作废这个号的登录凭据，在线的下线；不在线也成功。
	Kick(ctx context.Context, c *Client, pid string, opt OperationOptions) error
}

// ConfigEditor 由能在 Momoko 里编辑配置文档（游戏服务端的数据文件）的游戏实现：Momoko 保存草稿与版本，
// 发布时写回游戏服务端并热重载。
type ConfigEditor interface {
	// ConfigDocs 可以编辑的配置文档。
	ConfigDocs() []ConfigDoc
	// ReadConfig 读一份配置文档；没有这份文档为 ErrUnknownConfig。
	ReadConfig(ctx context.Context, c *Client, id string) (*ConfigDocument, error)
	// PublishConfig 发布一份配置文档（opt.DryRun 时只校验）；revision 为编辑所基于的版本，内容已被改过时错误码为 REVISION_MISMATCH。
	PublishConfig(ctx context.Context, c *Client, id string, content json.RawMessage, revision, comment string, opt OperationOptions) (*ConfigResult, error)
}

// ConfigDoc 一份可编辑的配置文档。
type ConfigDoc struct {
	ID    string
	Title string
}

// ConfigDocument 游戏服务端上的配置文档内容与版本。
type ConfigDocument struct {
	File     string
	Revision string
	Content  json.RawMessage
}

// ConfigResult 发布或校验配置文档的结果。
type ConfigResult struct {
	Valid    bool
	Error    string
	Revision string
}

// GM 操作的风险等级。
const (
	RiskLow    = "low"
	RiskMedium = "medium"
	RiskHigh   = "high"
	RiskDanger = "danger"
)

// GM 操作的作用对象。
const (
	TargetPlayer  = "player"
	TargetPlayers = "players"
	TargetServer  = "server"
)

// Operation 一个 GM 操作：标题、分组、风险、作用对象，以及能不能开放给玩家自助。
type Operation struct {
	ID          string
	Title       string
	Group       string
	Risk        string
	Target      string
	SelfService bool
}

// OperationCall 对一个目标调用游戏服务端（作用于服务器的操作 pid 为空），返回游戏服务端的回复。
type OperationCall func(ctx context.Context, pid string, opt OperationOptions) (proto.Message, error)

// Player Momoko 需要知道的玩家摘要（通行证游戏空间、启动器、GM 名单用）。
type Player struct {
	PID       string
	DisplayID string
	Account   string
	Name      string
	Level     int
	// Avatar 头像素材 key（各游戏自己的含义）
	Avatar string
}

var (
	// ErrUnknownOperation 这款游戏没有这个操作。
	ErrUnknownOperation = errors.New("mgp: unknown operation")
	// ErrInvalidParams 操作参数不合法。
	ErrInvalidParams = errors.New("mgp: invalid operation params")
	// ErrUnknownConfig 这款游戏没有这份配置文档。
	ErrUnknownConfig = errors.New("mgp: unknown config document")
)

// Params 解码操作参数（空参数为零值）。
func Params[T any](raw json.RawMessage) (T, error) {
	var p T
	if len(raw) > 0 && json.Unmarshal(raw, &p) != nil {
		return p, ErrInvalidParams
	}
	return p, nil
}

// FindOperation 在操作表里找一个操作。
func FindOperation(ops []Operation, id string) (Operation, bool) {
	for _, op := range ops {
		if op.ID == id {
			return op, true
		}
	}
	return Operation{}, false
}
