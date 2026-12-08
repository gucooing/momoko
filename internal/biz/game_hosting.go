package biz

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	entgameserver "momoko/internal/data/ent/gen/gameserver"
	entbackup "momoko/internal/data/ent/gen/gameserverbackup"
	enthistory "momoko/internal/data/ent/gen/gameserverhistory"
	entschema "momoko/internal/data/ent/schema"
	"momoko/pkg/auth"
	"momoko/pkg/backupzip"
	"momoko/pkg/file"
	"momoko/pkg/gobuild"
	"momoko/pkg/jsondoc"
	"momoko/pkg/logtail"
	"momoko/pkg/netprobe"
	"momoko/pkg/response"
	"momoko/pkg/servercore"
	"momoko/pkg/sqlitesnap"
	"momoko/pkg/task"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	gcpu "github.com/shirou/gopsutil/v4/cpu"
	gmem "github.com/shirou/gopsutil/v4/mem"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// gameHostingDir 托管时 Momoko 在服务端目录里使用的子目录（备份、上传的构建、配置历史）。
const gameHostingDir = ".momoko"

const (
	// GameServerConsoleWsPath 托管进程的控制台（WebSocket，?id=<服务器>&role=main|resource），权限 game:server。
	GameServerConsoleWsPath = "/api/v1/game/server-console/ws"
	// GameServerEventsPrefix 服务器实时动态（SSE，转发 MGP /events）：/api/v1/game/server-events/{id}，权限 game:server。
	GameServerEventsPrefix = "/api/v1/game/server-events/"
)

var (
	ErrGameNotHosted       = response.BadRequest("这台服务器不是托管模式")
	ErrGameProcessMissing  = response.BadRequest("托管进程（应用实例）已被删除，请在托管选项里重新创建")
	ErrGameHostingBusy     = response.BadRequest("这台服务器正在执行其他托管任务")
	ErrGameSettingsChanged = response.BadRequest("配置已被其他人修改，请刷新后重试")
	ErrGameHostedDirFailed = response.BadRequest("服务端目录未通过预检")
)

// gameHostingOptions 托管选项（存于 game_server.options）。
type gameHostingOptions struct {
	ConfigFile     string           `json:"configFile"`
	AutoStart      bool             `json:"autoStart"`
	AutoRestart    bool             `json:"autoRestart"`
	ResourceServer bool             `json:"resourceServer"`
	ResourceListen string           `json:"resourceListen"`
	ResourceRoot   string           `json:"resourceRoot"`
	Backup         gameBackupPolicy `json:"backup"`
}

// gameBackupPolicy 定时备份。
type gameBackupPolicy struct {
	Enabled       bool       `json:"enabled"`
	IntervalHours int        `json:"intervalHours"`
	Keep          int        `json:"keep"`
	LastRun       *time.Time `json:"lastRun,omitempty"`
}

func hostingOptionsOf(s *gen.GameServer) *gameHostingOptions {
	o := &gameHostingOptions{}
	if s.Options != "" {
		_ = json.Unmarshal([]byte(s.Options), o)
	}
	if o.Backup.IntervalHours <= 0 {
		o.Backup.IntervalHours = 24
	}
	if o.Backup.Keep <= 0 {
		o.Backup.Keep = 7
	}
	return o
}

func (o *gameHostingOptions) encode() string {
	raw, _ := json.Marshal(o)
	return string(raw)
}

// gameHostAdapter 托管用例需要的适配器能力（学マス：gakumasHosting；蓝色星原：azurpromiliaHosting）。
type gameHostAdapter interface {
	GameHostingDriver
	detect(ctx context.Context, dir, configFile string, listens map[string]string, selfID string) (*v1.DetectGameServerDirResponse, error)
	configure(dir string, spec *v1.GameServerHostedSpec, keyID, secret string) (*gameHostLayout, error)
	loadLayout(dir, configFile string) (*gameHostLayout, error)
	fillLayout(l *gameHostLayout, doc *jsondoc.Object)
	processes(l *gameHostLayout, opts *gameHostingOptions) []gameHostProcess
	settingsSchema() []*v1.GameSettingsSection
	checkBuild(path string) *v1.GameServerBuildInfo
	resolveBuildPath(dir, path string) string
	configKeys() gameHostConfigKeys
}

// gameHostConfigKeys 托管用例改写服务端配置时用到的配置项（点分路径）。
type gameHostConfigKeys struct {
	MGPKeyID  string
	MGPSecret string
	// MomokoURL 写入用户端对外地址的配置项；空为这个游戏不需要
	MomokoURL       string
	MomokoAppID     string
	MomokoAppSecret string
	// Pay 接入支付写入的配置项；nil 为这个游戏不支持接入支付
	Pay *gameHostPayKeys
}

// gameHostPayKeys 接入支付写入服务端配置的配置项：商户私钥与平台公钥；
// 商户号即服务端配置里的客户端应用 ID，下单地址即服务端配置里的 Momoko 地址。
type gameHostPayKeys struct {
	MerchantPrivateKey string
	PlatformPublicKey  string
}

// gameHostLayout 托管服务器在磁盘上的布局（驱动从服务端配置读出）。
type gameHostLayout struct {
	Dir        string
	ConfigFile string
	ConfigPath string
	Doc        *jsondoc.Object
	// Listens 配置里的监听，键由驱动定义（mgp 为 MGP 监听）
	Listens map[string]string
	// Probes 概览里直接探测的监听
	Probes    []gameHostProbe
	MGPKeyID  string
	MGPSecret string
	DataDir   string
	ResDir    string
	LogDir    string
	LogFile   bool
	DBDriver  string
	DBPath    string // sqlite 绝对路径
	// BackupDirs 备份时与配置、数据库一起打包的目录（绝对路径，只取服务端目录内的）
	BackupDirs []string
	// StopTimeout 写入停止命令后等服务端自行退出的秒数
	StopTimeout int
	Executable  string
	ResExe      string
	ResOrigin   string // 配置里的 resource_server_url
}

// gameHostProbe 一个直接探测的监听：tcp 连接一次；udp 看端口是否已被绑定。
type gameHostProbe struct {
	Key     string
	Network string
	Listen  string
}

// relPath 相对配置所在目录解析（与服务端的 config.Load 一致）。
func (l *gameHostLayout) relPath(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(filepath.Dir(l.ConfigPath), p)
}

// mgpEndpoint 托管服务器的 MGP 地址（监听 0.0.0.0 时经本机回环访问）。
func (l *gameHostLayout) mgpEndpoint() string {
	if l.MGPKeyID == "" {
		return ""
	}
	return "http://" + netprobe.DialAddr(l.Listens["mgp"])
}

// healthListen 没有接入 MGP 时用来判断服务端已就绪的 TCP 监听（第一个 TCP 探测）。
func (l *gameHostLayout) healthListen() string {
	for _, p := range l.Probes {
		if p.Network == "tcp" && p.Listen != "" {
			return p.Listen
		}
	}
	return ""
}

// gameHostProcess 一个托管进程的启动定义。
type gameHostProcess struct {
	Role        string
	Command     string
	StopCommand string
	StopTimeout int
	Listens     map[string]string
}

// checkGoBuild 读取一个服务端可执行文件的构建信息，并按模块与入口包确认它是这款游戏的服务端；版本取 -X 注入的变量。
func checkGoBuild(path, module, mainPath, versionVar string) *v1.GameServerBuildInfo {
	out := &v1.GameServerBuildInfo{Path: path}
	st, err := os.Stat(path)
	if err != nil {
		out.Error = "not_found"
		return out
	}
	if st.IsDir() {
		out.Error = "is_directory"
		return out
	}
	out.Exists = true
	out.Size = st.Size()
	out.ModifiedAt = timestamppb.New(st.ModTime())
	info, err := gobuild.Read(path)
	if err != nil {
		out.Error = "not_go_binary"
		return out
	}
	out.GoVersion = info.GoVersion
	out.Module = info.Module
	out.VcsRevision = info.VCSRevision
	if !info.VCSTime.IsZero() {
		out.VcsTime = timestamppb.New(info.VCSTime)
	}
	out.Version = info.Var(versionVar)
	if info.Module != module || info.MainPath != mainPath {
		out.Error = "wrong_module"
		return out
	}
	out.Valid = true
	return out
}

// resolveExecutablePath 候选构建：目录时取其中的服务端可执行文件；相对路径相对服务端目录。
func resolveExecutablePath(dir, path, executable string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, filepath.FromSlash(path))
	}
	if st, err := os.Stat(path); err == nil && st.IsDir() {
		return filepath.Join(path, exeName(executable))
	}
	return filepath.Clean(path)
}

// executableCheck 预检里的「服务端程序」一项。
func executableCheck(build *v1.GameServerBuildInfo) *v1.GameServerCheck {
	if build.Valid {
		return hostCheck("executable", "ok", map[string]string{"file": filepath.Base(build.Path), "version": build.Version, "size": strconv.FormatInt(build.Size, 10)}, nil)
	}
	return &v1.GameServerCheck{Key: "executable", State: "fail", Params: map[string]string{"file": filepath.Base(build.Path)}, ErrorCode: build.Error}
}

// detectConfig 预检读取配置：优先指定的文件，其次驱动的默认文件，都不存在时读模板（接入时由它复制生成）。
func detectConfig(out *v1.DetectGameServerDirResponse, dir, configFile, defaultFile, template string) (*gameHostLayout, *jsondoc.Object, bool) {
	if configFile == "" {
		configFile = defaultFile
	}
	out.ConfigFile = configFile
	l := &gameHostLayout{Dir: dir, ConfigFile: configFile, ConfigPath: filepath.Join(dir, configFile)}
	raw, err := os.ReadFile(l.ConfigPath)
	if err == nil {
		out.ConfigExists = true
	} else if errors.Is(err, os.ErrNotExist) {
		if tpl, terr := os.ReadFile(filepath.Join(dir, template)); terr == nil {
			raw, err = tpl, nil
			out.ConfigTemplate = template
		}
	}
	if err != nil {
		out.Checks = append(out.Checks, hostCheck("config", "fail", map[string]string{"file": configFile}, err))
		return nil, nil, false
	}
	doc, err := jsondoc.Parse(raw)
	if err != nil {
		out.Checks = append(out.Checks, hostCheck("config", "fail", map[string]string{"file": configFile}, err))
		return nil, nil, false
	}
	out.Checks = append(out.Checks, hostCheck("config", "ok", map[string]string{"file": configFile, "template": out.ConfigTemplate}, nil))
	return l, doc, true
}

// readConfigOrTemplate 读取配置；不存在时读模板。
func readConfigOrTemplate(dir, path, template string) (*jsondoc.Object, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		raw, err = os.ReadFile(filepath.Join(dir, filepath.Base(template)))
	}
	if err != nil {
		return nil, err
	}
	return jsondoc.Parse(raw)
}

func checksOK(checks []*v1.GameServerCheck) bool {
	for _, c := range checks {
		if c.State == "fail" {
			return false
		}
	}
	return true
}

// ErrGameNoResourceServer 驱动没有资源服务器（资源镜像）能力。
var ErrGameNoResourceServer = response.BadRequest("这款游戏的服务端没有资源服务器")

// hostCapable 托管驱动是否实现了某项能力。
func hostCapable(ha gameHostAdapter, capability string) bool {
	for _, c := range ha.Capabilities() {
		if c == capability {
			return true
		}
	}
	return false
}

type cachedLayout struct {
	path   string
	mod    time.Time
	size   int64
	layout *gameHostLayout
}

// GameHostingUsecase 托管：服务端进程是本机的应用实例（复用控制台、自启动、崩溃重启），
// 在其上提供专用设置、更新、资源、备份回档、文件与日志。只支持本机（node_id 为空）。
type GameHostingUsecase struct {
	servers   *GameServerUsecase
	instances *InstanceUsecase
	tasks     *task.Manager
	users     UserRepo
	log       *log.Helper
	config    ConfigRepo
	pay       *PayAdminUsecase

	mu      sync.Mutex
	busy    map[string]string // 服务器 → 进行中的独占任务（更新 / 回档 / 备份）
	resBusy map[string]string // 服务器 → 进行中的资源任务
	pending map[string]string // 服务器/角色 → stopping / restarting（异步停止中）
	layouts map[string]*cachedLayout
}

// 托管任务类型（任务管理器里的 type）。
const (
	gameTaskBuild    = "game.server.build"
	gameTaskResource = "game.server.resource"
	gameTaskBackup   = "game.server.backup"
	gameTaskRestore  = "game.server.restore"
)

func NewGameHostingUsecase(servers *GameServerUsecase, instances *InstanceUsecase, tasks *task.Manager, users UserRepo, config ConfigRepo, pay *PayAdminUsecase, logger log.Logger) *GameHostingUsecase {
	h := &GameHostingUsecase{
		servers:   servers,
		instances: instances,
		tasks:     tasks,
		users:     users,
		log:       log.NewHelper(log.With(logger, "module", "biz/game-hosting")),
		config:    config,
		pay:       pay,
		busy:      map[string]string{},
		resBusy:   map[string]string{},
		pending:   map[string]string{},
		layouts:   map[string]*cachedLayout{},
	}
	// 托管驱动注册到适配器上，适配器的接入方式与能力随之变为可托管。
	for _, d := range []struct {
		game    string
		hosting GameHostingDriver
	}{
		{"gakumas", &gakumasHosting{h: h}},
		{"azurpromilia", &azurpromiliaHosting{h: h}},
	} {
		if a, ok := GameAdapterByID(d.game); ok {
			next := *a
			next.Hosting = d.hosting
			RegisterGameAdapter(&next)
		}
	}
	ctx := context.Background()
	_ = tasks.Resume(ctx, gameTaskBuild, gameTaskResource, gameTaskBackup, gameTaskRestore)
	if err := servers.repo.FailInterrupted(ctx, "interrupted"); err != nil {
		h.log.Warnf("mark interrupted hosting records: %v", err)
	}
	go h.scheduleLoop()
	servers.SetHostedSync(h.syncFromConfig)
	return h
}

func hostAdapterOf(game string) (gameHostAdapter, bool) {
	a, ok := GameAdapterByID(game)
	if !ok || a.Hosting == nil {
		return nil, false
	}
	ha, ok := a.Hosting.(gameHostAdapter)
	return ha, ok
}

// actor 当前操作的管理员。
func (h *GameHostingUsecase) actor(ctx context.Context) (string, string) {
	a, ok := auth.FromContext(ctx)
	if !ok {
		return "", ""
	}
	if u, err := h.users.FindByID(ctx, a.UserID); err == nil {
		return a.UserID, displayUserName(u)
	}
	return a.UserID, ""
}

// history 写一条变更记录（失败只记日志）。
func (h *GameHostingUsecase) history(ctx context.Context, serverID, kind, action string, params map[string]string, result, message string) *gen.GameServerHistory {
	uid, name := h.actor(ctx)
	rec := &gen.GameServerHistory{
		ServerID:     serverID,
		Kind:         kind,
		Action:       action,
		Params:       params,
		Message:      message,
		OperatorID:   uid,
		OperatorName: name,
	}
	rec.Result = gameHistoryResult(result)
	if err := h.servers.repo.AddHistory(context.WithoutCancel(ctx), rec); err != nil {
		h.log.Warnf("add history of %s: %v", serverID, err)
	}
	return rec
}

func (h *GameHostingUsecase) finishHistory(rec *gen.GameServerHistory, result, message string, params map[string]string) {
	if rec == nil || rec.ID == "" {
		return
	}
	if err := h.servers.repo.FinishHistory(context.Background(), rec.ID, result, message, params); err != nil {
		h.log.Warnf("finish history %s: %v", rec.ID, err)
	}
}

// hosted 读取托管服务器、适配器与布局。
func (h *GameHostingUsecase) hosted(ctx context.Context, id string) (*gen.GameServer, gameHostAdapter, *gameHostLayout, *gameHostingOptions, error) {
	s, err := h.servers.Get(ctx, id)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if s.Mode != entgameserver.ModeHosted || s.InstallDir == "" {
		return nil, nil, nil, nil, ErrGameNotHosted
	}
	ha, ok := hostAdapterOf(s.Game)
	if !ok {
		return nil, nil, nil, nil, ErrGameAdapterModeLimit
	}
	opts := hostingOptionsOf(s)
	l, err := h.layoutOf(s, ha, opts)
	if err != nil {
		return nil, nil, nil, nil, response.BadRequest("读取服务端配置失败：" + err.Error())
	}
	return s, ha, l, opts, nil
}

// layoutOf 解析服务端配置（按文件修改时间缓存）。返回的布局只读，修改配置时另行解析。
func (h *GameHostingUsecase) layoutOf(s *gen.GameServer, ha gameHostAdapter, opts *gameHostingOptions) (*gameHostLayout, error) {
	path := filepath.Join(s.InstallDir, opts.ConfigFile)
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	c, ok := h.layouts[s.ID]
	h.mu.Unlock()
	if ok && c.path == path && c.mod.Equal(st.ModTime()) && c.size == st.Size() {
		return c.layout, nil
	}
	l, err := ha.loadLayout(s.InstallDir, opts.ConfigFile)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.layouts[s.ID] = &cachedLayout{path: path, mod: st.ModTime(), size: st.Size(), layout: l}
	h.mu.Unlock()
	return l, nil
}

func (h *GameHostingUsecase) forgetLayout(id string) {
	h.mu.Lock()
	delete(h.layouts, id)
	h.mu.Unlock()
}

// processState 某个角色的进程状态（只看内存里的进程管理器，不查库）。
func (h *GameHostingUsecase) processState(s *gen.GameServer, role string) string {
	for _, p := range s.Processes {
		if p.Role != role {
			continue
		}
		h.mu.Lock()
		pending := h.pending[s.ID+"/"+role]
		h.mu.Unlock()
		if pending != "" {
			return pending
		}
		if core, ok := h.instances.instance.Get(p.InstanceID); ok && core.Running() {
			return GameStateRunning
		}
		return GameStateStopped
	}
	return ""
}

func (h *GameHostingUsecase) serverRunning(ctx context.Context, id string) bool {
	s, err := h.servers.Get(ctx, id)
	if err != nil || s.Mode != entgameserver.ModeHosted {
		return false
	}
	return h.processState(s, "main") == GameStateRunning
}

// instanceCore 读取应用实例并确保进程管理器里有它。
func (h *GameHostingUsecase) instanceCore(ctx context.Context, id string) (*gen.Instance, *servercore.Server, error) {
	item, err := h.servers.repo.GetInstance(ctx, id)
	if gen.IsNotFound(err) {
		return nil, nil, ErrGameProcessMissing
	}
	if err != nil {
		return nil, nil, ErrSystem(err)
	}
	core, err := h.instances.ensureInstance(item)
	if err != nil {
		return nil, nil, err
	}
	return item, core, nil
}

func processInstanceID(s *gen.GameServer, role string) string {
	for _, p := range s.Processes {
		if p.Role == role {
			return p.InstanceID
		}
	}
	return ""
}

func roleExecutable(ha gameHostAdapter, role string) string {
	for _, r := range ha.Spec().Roles {
		if r.Key == role {
			return r.Executable
		}
	}
	return role
}

// ensureProcesses 按布局创建或更新托管进程的应用实例；不再需要的角色停止并删除。
func (h *GameHostingUsecase) ensureProcesses(ctx context.Context, s *gen.GameServer, ha gameHostAdapter, l *gameHostLayout, opts *gameHostingOptions, ownerID string) error {
	defs := ha.processes(l, opts)
	existing := map[string]string{}
	for _, p := range s.Processes {
		existing[p.Role] = p.InstanceID
	}
	// 同一服务端目录下遗留的托管进程（以前切换接入方式后留在应用列表里的）：按可执行文件认领，
	// 而不是再建一个新的；认领不了的在最后删除，避免应用列表里越堆越多。
	tracked := map[string]bool{}
	for _, id := range existing {
		tracked[id] = true
	}
	var strays []*gen.Instance
	if list, err := h.servers.repo.ListHostedInstances(ctx, s.InstallDir); err == nil {
		for _, it := range list {
			if !tracked[it.ID] && !h.instanceOfOtherServer(ctx, s.ID, it.ID) {
				strays = append(strays, it)
			}
		}
	}
	for _, d := range defs {
		if _, ok := existing[d.Role]; ok {
			continue
		}
		exe := roleExecutable(ha, d.Role)
		for i, it := range strays {
			if it != nil && strings.HasPrefix(strings.TrimSpace(it.StartCommand), exe) {
				existing[d.Role] = it.ID
				strays[i] = nil
				break
			}
		}
	}
	var out []entschema.GameServerProcess
	for _, d := range defs {
		name := s.Name + " · " + roleExecutable(ha, d.Role)
		stop := d.StopCommand
		timeout := int32(d.StopTimeout)
		dir := s.InstallDir
		if id, ok := existing[d.Role]; ok {
			delete(existing, d.Role)
			item, err := h.servers.repo.GetInstance(ctx, id)
			if err == nil {
				owner := ownerID
				if item.Edges.User != nil {
					owner = item.Edges.User.ID
				}
				cmd := d.Command
				req := &v1.UpdateInstanceRequest{
					Id:           id,
					Name:         &name,
					StartCommand: &cmd,
					StopCommand:  &stop,
					InstancePath: &dir,
					AutoStart:    &opts.AutoStart,
					AutoRestart:  &opts.AutoRestart,
					StopTimeout:  &timeout,
				}
				updated, err := h.instances.repo.UpdateInstance(ctx, item, req, owner, nil)
				if err != nil {
					return ErrSystem(err)
				}
				if _, err := h.instances.ensureInstance(updated); err != nil {
					return err
				}
				out = append(out, entschema.GameServerProcess{Role: d.Role, InstanceID: id})
				continue
			}
			if !gen.IsNotFound(err) {
				return ErrSystem(err)
			}
		}
		if ownerID == "" {
			return ErrTokenInvalid
		}
		info, err := h.instances.CreateInstance(ctx, &v1.CreateInstanceRequest{
			Name:         name,
			Tags:         "game",
			StartCommand: d.Command,
			InstancePath: dir,
			StopCommand:  stop,
			AutoStart:    opts.AutoStart,
			AutoRestart:  opts.AutoRestart,
			StopTimeout:  timeout,
		}, ownerID)
		if err != nil {
			return err
		}
		out = append(out, entschema.GameServerProcess{Role: d.Role, InstanceID: info.Id})
	}
	for _, id := range existing {
		h.removeInstance(ctx, id)
	}
	for _, it := range strays {
		if it != nil {
			h.removeInstance(ctx, it.ID)
		}
	}
	s.Processes = out
	return nil
}

// removeInstance 停止并删除一个托管进程的应用实例。
func (h *GameHostingUsecase) removeInstance(ctx context.Context, id string) {
	item, err := h.servers.repo.GetInstance(ctx, id)
	if err != nil {
		return
	}
	if core, ok := h.instances.instance.Get(id); ok && core.Running() {
		_ = core.Stop()
	}
	owner := ""
	if item.Edges.User != nil {
		owner = item.Edges.User.ID
	}
	if err := h.instances.DeleteInstance(ctx, owner, id); err != nil {
		h.log.Warnf("delete hosted instance %s: %v", id, err)
	}
}

// removeHostedInstances 停止并删除这台服务器的全部托管进程：记录在案的，以及同一服务端目录下遗留的托管进程
// （以前切换接入方式时没有删除、只解除了关联的那些）。
func (h *GameHostingUsecase) removeHostedInstances(ctx context.Context, s *gen.GameServer) {
	seen := map[string]bool{}
	for _, p := range s.Processes {
		seen[p.InstanceID] = true
		h.removeInstance(ctx, p.InstanceID)
	}
	if s.InstallDir == "" {
		return
	}
	stray, err := h.servers.repo.ListHostedInstances(ctx, s.InstallDir)
	if err != nil {
		h.log.Warnf("list hosted instances of %s: %v", s.ID, err)
		return
	}
	for _, it := range stray {
		if !seen[it.ID] && !h.instanceOfOtherServer(ctx, s.ID, it.ID) {
			h.removeInstance(ctx, it.ID)
		}
	}
}

// instanceOfOtherServer 这个应用实例是否是另一台服务器正在用的托管进程（同一目录被两台服务器托管时不误删）。
func (h *GameHostingUsecase) instanceOfOtherServer(ctx context.Context, selfID, instanceID string) bool {
	list, err := h.servers.repo.List(ctx)
	if err != nil {
		return true
	}
	for _, o := range list {
		if o.ID == selfID {
			continue
		}
		for _, p := range o.Processes {
			if p.InstanceID == instanceID {
				return true
			}
		}
	}
	return false
}

// Detect 识别服务端目录（接入前的预检）。
func (h *GameHostingUsecase) Detect(ctx context.Context, req *v1.DetectGameServerDirRequest) (*v1.DetectGameServerDirResponse, error) {
	ha, ok := hostAdapterOf(req.Game)
	if !ok {
		return nil, ErrGameAdapterModeLimit
	}
	out, err := ha.detect(ctx, req.InstallDir, req.ConfigFile, req.Listens, req.ServerId)
	if err != nil {
		return nil, err
	}
	out.HostName = LocalNodeInfo(ctx).Hostname
	return out, nil
}

// setupHosted 预检、写配置（监听、MGP 密钥）、创建进程，并把托管信息写到 s 上（不落库）。
func (h *GameHostingUsecase) setupHosted(ctx context.Context, s *gen.GameServer, ha gameHostAdapter, spec *v1.GameServerHostedSpec, ownerID string) error {
	if spec == nil {
		return ErrGameServerInvalid
	}
	det, err := ha.detect(ctx, spec.InstallDir, spec.ConfigFile, mergeListens(spec), s.ID)
	if err != nil {
		return err
	}
	if !det.Ok {
		for _, c := range det.Checks {
			if c.State == "fail" {
				return response.BadRequest("服务端目录未通过预检：" + c.Key)
			}
		}
		return ErrGameHostedDirFailed
	}
	if spec.ResourceServer && !det.HasResourceServer {
		return response.BadRequest("服务端目录里没有资源服务器可执行文件")
	}
	opts := hostingOptionsOf(s)
	opts.ConfigFile = det.ConfigFile
	opts.AutoStart, opts.AutoRestart = spec.AutoStart, spec.AutoRestart
	opts.ResourceServer = spec.ResourceServer
	if opts.ResourceServer {
		opts.ResourceListen = firstNonEmpty(spec.ResourceListen, det.Listens["resource"])
		opts.ResourceRoot = firstNonEmpty(spec.ResourceRoot, det.ResourceRoot)
		if !validListen(opts.ResourceListen) {
			return response.BadRequest("资源服务器监听地址无效")
		}
		if opts.ResourceRoot != "" && !filepath.IsAbs(opts.ResourceRoot) {
			return response.BadRequest("资源数据目录必须是绝对路径")
		}
	}
	keyID, secret := "", ""
	if spec.GenerateKey {
		// 密钥由前端生成（与服务端 mgp keygen 同格式）或手动填写，这里只校验后写入配置。
		if keyID, secret, err = ValidateMGPKey(spec.KeyId, spec.Secret); err != nil {
			return err
		}
	}
	// 资源服务器的对外地址写进服务端配置的 resource_server_url（以配置为准，Momoko 不另存）
	origin := strings.TrimRight(firstNonEmpty(spec.ResourceOrigin, det.ResourceOrigin), "/")
	if opts.ResourceServer && origin != "" && !validOrigin(origin) {
		return response.BadRequest("资源服务器 origin 无效")
	}
	cfg := &v1.GameServerHostedSpec{
		ConfigFile:     det.ConfigFile,
		ConfigTemplate: det.ConfigTemplate,
		Listens:        spec.Listens,
		ResourceServer: opts.ResourceServer,
		ResourceOrigin: origin,
	}
	l, err := ha.configure(det.InstallDir, cfg, keyID, secret)
	if err != nil {
		return response.BadRequest("写入服务端配置失败：" + err.Error())
	}
	s.Mode = entgameserver.ModeHosted
	s.InstallDir = det.InstallDir
	s.NodeID = ""
	if err := h.applyLayoutMGP(s, l, keyID != ""); err != nil {
		return err
	}
	if err := h.ensureProcesses(ctx, s, ha, l, opts, ownerID); err != nil {
		return err
	}
	s.Options = opts.encode()
	h.forgetLayout(s.ID)
	return nil
}

func mergeListens(spec *v1.GameServerHostedSpec) map[string]string {
	out := map[string]string{}
	for k, v := range spec.Listens {
		out[k] = v
	}
	if spec.ResourceListen != "" {
		out["resource"] = spec.ResourceListen
	}
	return out
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// syncFromConfig 托管服务器的接入信息以服务端配置文件为准：不管配置是在专用设置、文件管理还是直接在磁盘上改的，
// 读取服务器时都按当前配置刷新 MGP 地址与密钥；有变化才写库并清掉客户端缓存。配置读不了时保持原样。
func (h *GameHostingUsecase) syncFromConfig(ctx context.Context, s *gen.GameServer) {
	if s.InstallDir == "" {
		return
	}
	ha, ok := hostAdapterOf(s.Game)
	if !ok {
		return
	}
	l, err := h.layoutOf(s, ha, hostingOptionsOf(s))
	if err != nil {
		return
	}
	endpoint, keyID, secret := "", "", ""
	if l.MGPKeyID != "" && l.MGPSecret != "" {
		endpoint, keyID, secret = l.mgpEndpoint(), l.MGPKeyID, l.MGPSecret
	}
	current := ""
	if s.Secret != "" {
		current, _ = gameBox().Decrypt(s.Secret)
	}
	if endpoint == s.MgpEndpoint && keyID == s.KeyID && secret == current {
		return
	}
	keyChanged := keyID != "" && (keyID != s.KeyID || secret != current)
	if err := h.applyLayoutMGP(s, l, keyChanged); err != nil {
		return
	}
	if _, err := h.servers.repo.Update(ctx, s); err != nil {
		h.log.Warnf("sync %s from config: %v", s.ID, err)
	}
	h.servers.forget(s.ID)
}

// applyLayoutMGP 用服务端配置里的 MGP 监听与密钥更新接入信息（托管服务器的 MGP 以配置为准）。
func (h *GameHostingUsecase) applyLayoutMGP(s *gen.GameServer, l *gameHostLayout, rotated bool) error {
	if l.MGPKeyID == "" || l.MGPSecret == "" {
		s.MgpEndpoint, s.KeyID, s.Secret = "", "", ""
		return nil
	}
	enc, err := EncryptGameSecret(l.MGPSecret)
	if err != nil {
		return ErrSystem(err)
	}
	s.MgpEndpoint, s.KeyID, s.Secret = l.mgpEndpoint(), l.MGPKeyID, enc
	if rotated {
		now := time.Now()
		s.KeyRotatedAt = &now
	}
	return nil
}

// CreateHosted 托管接入：预检 → 写配置 → 创建进程 → 落库 → 按需启动。
func (h *GameHostingUsecase) CreateHosted(ctx context.Context, req *v1.CreateGameServerRequest) (*gen.GameServer, error) {
	adapter, ok := GameAdapterByID(req.Game)
	if !ok {
		return nil, ErrGameAdapterNotFound
	}
	if !adapter.SupportsMode("hosted") {
		return nil, ErrGameAdapterModeLimit
	}
	ha, _ := hostAdapterOf(req.Game)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, response.BadRequest("名称不能为空")
	}
	ownerID, _ := h.actor(ctx)
	if ownerID == "" {
		return nil, ErrTokenInvalid
	}
	s := &gen.GameServer{
		ID:     uuid.NewString(),
		Game:   req.Game,
		Name:   name,
		Tags:   normalizeTags(req.Tags),
		Mode:   entgameserver.ModeHosted,
		Remark: req.Remark,
	}
	if err := h.setupHosted(ctx, s, ha, req.Hosted, ownerID); err != nil {
		return nil, err
	}
	created, err := h.servers.repo.Create(ctx, s)
	if err != nil {
		for _, p := range s.Processes {
			h.removeInstance(ctx, p.InstanceID)
		}
		return nil, ErrSystem(err)
	}
	h.history(ctx, created.ID, "mode", "create", map[string]string{"mode": "hosted", "dir": created.InstallDir}, "success", "")
	if req.Hosted.Start {
		if err := h.startRoles(ctx, created, ""); err != nil {
			h.history(ctx, created.ID, "process", "start", nil, "failed", err.Error())
		}
	}
	return created, nil
}

// SwitchMode 切换接入方式。
func (h *GameHostingUsecase) SwitchMode(ctx context.Context, req *v1.SwitchGameServerModeRequest) (*gen.GameServer, error) {
	s, err := h.servers.Get(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	adapter, ok := GameAdapterByID(s.Game)
	if !ok || !adapter.SupportsMode(req.Mode) {
		return nil, ErrGameAdapterModeLimit
	}
	from := string(s.Mode)
	switch req.Mode {
	case "remote":
		if s.Mode != entgameserver.ModeHosted {
			return nil, ErrGameServerInvalid
		}
		if h.isBusy(s.ID) {
			return nil, ErrGameHostingBusy
		}
		if req.MgpEndpoint != "" {
			if err := h.servers.applyMGP(s, req.MgpEndpoint, req.KeyId, req.Secret); err != nil {
				return nil, err
			}
		}
		if !MGPConfigured(s) {
			return nil, response.BadRequest("仅 GM 需要 MGP 地址与密钥")
		}
		// 托管进程属于这台服务器：切走时一并停止并删除（包括以前遗留在应用列表里的同目录托管进程）
		h.removeHostedInstances(ctx, s)
		s.Mode = entgameserver.ModeRemote
		s.Processes = nil
		s.InstallDir = ""
		s.Options = ""
	case "hosted":
		if s.Mode != entgameserver.ModeRemote {
			return nil, ErrGameServerInvalid
		}
		ha, _ := hostAdapterOf(s.Game)
		ownerID, _ := h.actor(ctx)
		if ownerID == "" {
			return nil, ErrTokenInvalid
		}
		if err := h.setupHosted(ctx, s, ha, req.Hosted, ownerID); err != nil {
			return nil, err
		}
	default:
		return nil, ErrGameServerInvalid
	}
	updated, err := h.servers.repo.Update(ctx, s)
	if err != nil {
		return nil, ErrSystem(err)
	}
	h.servers.forget(s.ID)
	h.forgetLayout(s.ID)
	h.history(ctx, s.ID, "mode", "switch", map[string]string{"from": from, "to": req.Mode}, "success", "")
	if req.Mode == "hosted" && req.Hosted != nil && req.Hosted.Start {
		if err := h.startRoles(ctx, updated, ""); err != nil {
			h.history(ctx, s.ID, "process", "start", nil, "failed", err.Error())
		}
	}
	return updated, nil
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// RotateKey 轮换托管服务器的 MGP 密钥：写入服务端配置，Momoko 同步保存；运行中按需重启使其生效。
func (h *GameHostingUsecase) RotateKey(ctx context.Context, req *v1.RotateGameServerKeyRequest) (*v1.RotateGameServerKeyResponse, *gen.GameServer, error) {
	s, ha, _, opts, err := h.hosted(ctx, req.Id)
	if err != nil {
		return nil, nil, err
	}
	if h.isBusy(s.ID) {
		return nil, nil, ErrGameHostingBusy
	}
	// 新密钥由前端生成，这里只校验后写入配置。
	keyID, secret, err := ValidateMGPKey(req.KeyId, req.Secret)
	if err != nil {
		return nil, nil, err
	}
	l, err := ha.loadLayout(s.InstallDir, opts.ConfigFile)
	if err != nil {
		return nil, nil, response.BadRequest("读取服务端配置失败：" + err.Error())
	}
	keys := ha.configKeys()
	if err := l.Doc.Assign(keys.MGPKeyID, keyID); err != nil {
		return nil, nil, ErrSystem(err)
	}
	if err := l.Doc.Assign(keys.MGPSecret, secret); err != nil {
		return nil, nil, ErrSystem(err)
	}
	if err := writeConfigDoc(s.InstallDir, l.ConfigPath, l.Doc); err != nil {
		return nil, nil, ErrSystem(err)
	}
	ha.fillLayout(l, l.Doc)
	if err := h.applyLayoutMGP(s, l, true); err != nil {
		return nil, nil, err
	}
	updated, err := h.servers.repo.Update(ctx, s)
	if err != nil {
		return nil, nil, ErrSystem(err)
	}
	h.servers.forget(s.ID)
	h.forgetLayout(s.ID)
	out := &v1.RotateGameServerKeyResponse{KeyId: keyID}
	if h.processState(updated, "main") == GameStateRunning {
		if req.Restart {
			h.restartAsync(ctx, updated, "main")
			out.Restarted = true
		} else {
			out.PendingRestart = true
		}
	}
	h.history(ctx, s.ID, "key", "rotate", map[string]string{"keyId": keyID, "restarted": boolStr(out.Restarted)}, "success", "")
	return out, updated, nil
}

// IssueClientApp 生成客户端应用凭据：secretOnly 只换应用密钥，否则应用 ID 与应用密钥一起换（第一次生成也是这样）；
// 旧凭据立即失效，应用密钥明文只在这次返回。与轮换 MGP 密钥相同：托管服务器先把凭据写进服务端配置（驱动给出的
// 配置项，momoko.app_id、momoko.app_secret；服务端配置有 Momoko 地址这一项时（momoko.url）一并写入，
// 这时通行证对外地址未配置或不是 http(s) origin 即失败；配置写不了也失败，Momoko 不保存），Momoko 再同步保存，
// 运行中按需重启使其生效，并写一条变更记录；仅 GM 的服务器只保存到 Momoko，由管理员写进服务端配置。
func (h *GameHostingUsecase) IssueClientApp(ctx context.Context, id string, secretOnly, restart bool) (*v1.GameServerClientAppResponse, *gen.GameServer, error) {
	s, err := h.servers.clientAppServer(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if s.Mode != entgameserver.ModeHosted {
		appID, secret, err := h.servers.prepareClientApp(ctx, s, secretOnly)
		if err != nil {
			return nil, nil, err
		}
		updated, err := h.servers.saveClientApp(ctx, s, appID, secret)
		if err != nil {
			return nil, nil, err
		}
		return &v1.GameServerClientAppResponse{AppId: appID, AppSecret: secret}, updated, nil
	}
	s, ha, _, opts, err := h.hosted(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if h.isBusy(s.ID) {
		return nil, nil, ErrGameHostingBusy
	}
	keys := ha.configKeys()
	momokoURL := ""
	if keys.MomokoURL != "" {
		if momokoURL, err = PassportURL(ctx, h.config); err != nil {
			return nil, nil, ErrSystem(err)
		}
		if momokoURL == "" {
			return nil, nil, ErrPassportURLUnset
		}
	}
	appID, secret, err := h.servers.prepareClientApp(ctx, s, secretOnly)
	if err != nil {
		return nil, nil, err
	}
	l, err := ha.loadLayout(s.InstallDir, opts.ConfigFile)
	if err != nil {
		return nil, nil, response.BadRequest("读取服务端配置失败：" + err.Error())
	}
	if keys.MomokoURL != "" {
		if err := l.Doc.Assign(keys.MomokoURL, momokoURL); err != nil {
			return nil, nil, ErrSystem(err)
		}
	}
	if err := l.Doc.Assign(keys.MomokoAppID, appID); err != nil {
		return nil, nil, ErrSystem(err)
	}
	if err := l.Doc.Assign(keys.MomokoAppSecret, secret); err != nil {
		return nil, nil, ErrSystem(err)
	}
	if err := writeConfigDoc(s.InstallDir, l.ConfigPath, l.Doc); err != nil {
		return nil, nil, ErrSystem(err)
	}
	updated, err := h.servers.saveClientApp(ctx, s, appID, secret)
	if err != nil {
		return nil, nil, err
	}
	h.forgetLayout(s.ID)
	out := &v1.GameServerClientAppResponse{AppId: appID, AppSecret: secret}
	if h.processState(updated, "main") == GameStateRunning {
		if restart {
			h.restartAsync(ctx, updated, "main")
			out.Restarted = true
		} else {
			out.PendingRestart = true
		}
	}
	action := "clientApp"
	if secretOnly {
		action = "clientAppSecret"
	}
	h.history(ctx, s.ID, "key", action, map[string]string{"appId": appID, "restarted": boolStr(out.Restarted)}, "success", "")
	return out, updated, nil
}

var ErrGamePayUnsupported = response.BadRequest("这个游戏不支持接入支付")

// ConnectPay 接入支付：这台服务器成为游戏服务器商户（商户号为它的客户端应用 ID），按填写的通知地址生成新的商户私钥与平台公钥。
// 托管服务器把两把密钥写进服务端配置后才保存商户，并按需重启；仅 GM 的服务器由管理员按回包填写。
func (h *GameHostingUsecase) ConnectPay(ctx context.Context, req *v1.ConnectGameServerPayRequest) (*v1.GameServerPayResponse, *gen.GameServer, error) {
	s, err := h.servers.Get(ctx, req.Id)
	if err != nil {
		return nil, nil, err
	}
	ha, ok := hostAdapterOf(s.Game)
	if !ok || ha.configKeys().Pay == nil {
		return nil, nil, ErrGamePayUnsupported
	}
	keys := ha.configKeys().Pay
	d, err := h.pay.DraftGameServerMerchant(ctx, s, strings.TrimSpace(req.NotifyUrl))
	if err != nil {
		return nil, nil, err
	}
	out := &v1.GameServerPayResponse{
		MerchantPrivateKey: d.MerchantPrivateKey,
		PlatformPublicKey:  d.PlatformPublicKey,
	}
	if s.Mode != entgameserver.ModeHosted {
		if err := h.pay.SaveMerchant(ctx, d); err != nil {
			return nil, nil, err
		}
		return out, s, nil
	}
	if s.InstallDir == "" {
		return nil, nil, ErrGameNotHosted
	}
	if h.isBusy(s.ID) {
		return nil, nil, ErrGameHostingBusy
	}
	l, err := ha.loadLayout(s.InstallDir, hostingOptionsOf(s).ConfigFile)
	if err != nil {
		return nil, nil, response.BadRequest("读取服务端配置失败：" + err.Error())
	}
	for _, kv := range [][2]string{
		{keys.MerchantPrivateKey, out.MerchantPrivateKey},
		{keys.PlatformPublicKey, out.PlatformPublicKey},
	} {
		if err := l.Doc.Assign(kv[0], kv[1]); err != nil {
			return nil, nil, ErrSystem(err)
		}
	}
	if err := writeConfigDoc(s.InstallDir, l.ConfigPath, l.Doc); err != nil {
		return nil, nil, ErrSystem(err)
	}
	h.forgetLayout(s.ID)
	if err := h.pay.SaveMerchant(ctx, d); err != nil {
		return nil, nil, err
	}
	if h.processState(s, "main") == GameStateRunning {
		if req.Restart {
			h.restartAsync(ctx, s, "main")
			out.Restarted = true
		} else {
			out.PendingRestart = true
		}
	}
	h.history(ctx, s.ID, "key", "pay", map[string]string{"merchantNo": d.No, "restarted": boolStr(out.Restarted)}, "success", "")
	return out, s, nil
}

// startRoles 启动进程：资源服务器先于游戏服务端（服务端的状态里会探测资源服务器）。
func (h *GameHostingUsecase) startRoles(ctx context.Context, s *gen.GameServer, role string) error {
	roles := []string{"resource", "main"}
	if role != "" {
		roles = []string{role}
	}
	for _, r := range roles {
		id := processInstanceID(s, r)
		if id == "" {
			if role != "" {
				return ErrGameServerInvalid
			}
			continue
		}
		item, core, err := h.instanceCore(ctx, id)
		if err != nil {
			// 启动全部进程时跳过已被删除的应用实例（详情页会提示重新创建）
			if role == "" && errors.Is(err, ErrGameProcessMissing) {
				continue
			}
			return err
		}
		if item.Maintenance {
			return ErrInstanceMaintenance
		}
		if core.Running() {
			continue
		}
		if err := ensureWorkDir(core.Dir()); err != nil {
			return ErrSystem(err)
		}
		if err := core.Start(); err != nil {
			return response.BadRequest(err.Error())
		}
	}
	return nil
}

// stopRoles 停止进程（游戏服务端先停，停服时它要保存全部玩家）。阻塞直到停止。
func (h *GameHostingUsecase) stopRoles(ctx context.Context, s *gen.GameServer, role string, force bool) error {
	roles := []string{"main", "resource"}
	if role != "" {
		roles = []string{role}
	}
	for _, r := range roles {
		id := processInstanceID(s, r)
		if id == "" {
			continue
		}
		_, core, err := h.instanceCore(ctx, id)
		if err != nil {
			if errors.Is(err, ErrGameProcessMissing) {
				continue
			}
			return err
		}
		if !core.Running() {
			continue
		}
		if force {
			err = core.ForceStop()
		} else {
			err = core.Stop()
		}
		if err != nil {
			return response.BadRequest(err.Error())
		}
	}
	return nil
}

func (h *GameHostingUsecase) setPending(serverID, role, state string) {
	h.mu.Lock()
	if state == "" {
		delete(h.pending, serverID+"/"+role)
	} else {
		h.pending[serverID+"/"+role] = state
	}
	h.mu.Unlock()
}

// stopAsync / restartAsync 停止可能要等服务端保存全部玩家（超过请求超时），放到后台执行。
func (h *GameHostingUsecase) stopAsync(ctx context.Context, s *gen.GameServer, role string, force bool) {
	roles := []string{role}
	if role == "" {
		roles = []string{"main", "resource"}
	}
	for _, r := range roles {
		if processInstanceID(s, r) != "" {
			h.setPending(s.ID, r, "stopping")
		}
	}
	bg := context.WithoutCancel(ctx)
	go func() {
		defer func() {
			for _, r := range roles {
				h.setPending(s.ID, r, "")
			}
		}()
		if err := h.stopRoles(bg, s, role, force); err != nil {
			h.history(bg, s.ID, "process", "stop", map[string]string{"role": role}, "failed", err.Error())
		}
	}()
}

func (h *GameHostingUsecase) restartAsync(ctx context.Context, s *gen.GameServer, role string) {
	roles := []string{role}
	if role == "" {
		roles = []string{"main", "resource"}
	}
	for _, r := range roles {
		if processInstanceID(s, r) != "" {
			h.setPending(s.ID, r, "restarting")
		}
	}
	bg := context.WithoutCancel(ctx)
	go func() {
		defer func() {
			for _, r := range roles {
				h.setPending(s.ID, r, "")
			}
		}()
		if err := h.stopRoles(bg, s, role, false); err != nil {
			h.history(bg, s.ID, "process", "restart", map[string]string{"role": role}, "failed", err.Error())
			return
		}
		for _, r := range roles {
			h.setPending(s.ID, r, "starting")
		}
		if err := h.startRoles(bg, s, role); err != nil {
			h.history(bg, s.ID, "process", "restart", map[string]string{"role": role}, "failed", err.Error())
		}
	}()
}

// Control 启动 / 停止 / 重启托管进程。
func (h *GameHostingUsecase) Control(ctx context.Context, req *v1.ControlGameServerRequest) (*gen.GameServer, error) {
	s, _, _, _, err := h.hosted(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if req.Role != "" && processInstanceID(s, req.Role) == "" {
		return nil, ErrGameServerInvalid
	}
	if h.isBusy(s.ID) {
		return nil, ErrGameHostingBusy
	}
	switch req.Action {
	case "start":
		if err := h.startRoles(ctx, s, req.Role); err != nil {
			return nil, err
		}
	case "stop":
		h.stopAsync(ctx, s, req.Role, req.Force)
	case "restart":
		h.restartAsync(ctx, s, req.Role)
	default:
		return nil, ErrGameServerInvalid
	}
	return s, nil
}

// UpdateHosting 修改托管选项，并据此更新（或重新创建缺失的）进程。
func (h *GameHostingUsecase) UpdateHosting(ctx context.Context, req *v1.UpdateGameServerHostingRequest) (*gen.GameServer, error) {
	s, ha, l, opts, err := h.hosted(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if h.isBusy(s.ID) {
		return nil, ErrGameHostingBusy
	}
	opts.AutoStart, opts.AutoRestart = req.AutoStart, req.AutoRestart
	opts.ResourceServer = req.ResourceServer
	if opts.ResourceServer {
		if !hostCapable(ha, "resource") {
			return nil, ErrGameNoResourceServer
		}
		if _, err := os.Stat(l.ResExe); err != nil {
			return nil, response.BadRequest("服务端目录里没有资源服务器可执行文件")
		}
		opts.ResourceListen = firstNonEmpty(req.ResourceListen, opts.ResourceListen, gakumasDefaultResourceListen)
		opts.ResourceRoot = firstNonEmpty(req.ResourceRoot, opts.ResourceRoot, gakumasResourceRoot(s.InstallDir))
		if !validListen(opts.ResourceListen) {
			return nil, ErrGameServerInvalid
		}
		if opts.ResourceRoot != "" && !filepath.IsAbs(opts.ResourceRoot) {
			return nil, response.BadRequest("资源数据目录必须是绝对路径")
		}
		// 对外地址在服务端配置里（resource_server_url）：改了就写回配置
		if origin := strings.TrimRight(strings.TrimSpace(req.ResourceOrigin), "/"); origin != "" && origin != l.ResOrigin {
			if !validOrigin(origin) {
				return nil, response.BadRequest("资源服务器 origin 无效")
			}
			nl, err := ha.loadLayout(s.InstallDir, opts.ConfigFile)
			if err != nil {
				return nil, response.BadRequest("读取服务端配置失败：" + err.Error())
			}
			if err := nl.Doc.Assign("resource_server_url", origin); err != nil {
				return nil, ErrSystem(err)
			}
			if err := writeConfigDoc(s.InstallDir, nl.ConfigPath, nl.Doc); err != nil {
				return nil, ErrSystem(err)
			}
			ha.fillLayout(nl, nl.Doc)
			h.forgetLayout(s.ID)
			l = nl
		}
	}
	ownerID, _ := h.actor(ctx)
	if err := h.ensureProcesses(ctx, s, ha, l, opts, ownerID); err != nil {
		return nil, err
	}
	s.Options = opts.encode()
	updated, err := h.servers.repo.Update(ctx, s)
	if err != nil {
		return nil, ErrSystem(err)
	}
	h.history(ctx, s.ID, "process", "options", map[string]string{
		"autoStart": boolStr(opts.AutoStart), "autoRestart": boolStr(opts.AutoRestart), "resourceServer": boolStr(opts.ResourceServer),
	}, "success", "")
	return updated, nil
}

// Delete 删除服务器；托管时同时停止并删除它的托管进程（应用实例）。
func (h *GameHostingUsecase) Delete(ctx context.Context, req *v1.DeleteGameServerRequest) error {
	s, err := h.servers.Get(ctx, req.Id)
	if err != nil {
		return err
	}
	if h.isBusy(s.ID) {
		return ErrGameHostingBusy
	}
	if s.Mode == entgameserver.ModeHosted {
		h.removeHostedInstances(ctx, s)
	}
	if err := h.servers.DeleteServer(ctx, s.ID); err != nil {
		return err
	}
	h.forgetLayout(s.ID)
	return nil
}

// describe 补充托管服务器详情。
func (h *GameHostingUsecase) describe(ctx context.Context, s *gen.GameServer, info *v1.GameServerInfo) {
	opts := hostingOptionsOf(s)
	info.Hosting = &v1.GameServerHostingOptions{
		ConfigFile:     opts.ConfigFile,
		AutoStart:      opts.AutoStart,
		AutoRestart:    opts.AutoRestart,
		ResourceServer: opts.ResourceServer,
		ResourceListen: opts.ResourceListen,
		ResourceRoot:   opts.ResourceRoot,
	}
	info.HostName = LocalNodeInfo(ctx).Hostname
	ha, ok := hostAdapterOf(s.Game)
	var l *gameHostLayout
	if ok {
		l, _ = h.layoutOf(s, ha, opts)
	}
	if l != nil {
		info.Hosting.StopTimeout = int32(l.StopTimeout)
		info.Hosting.ResourceOrigin = l.ResOrigin
	}
	info.Processes = nil
	for _, p := range s.Processes {
		pi := &v1.GameServerProcessInfo{Role: p.Role, InstanceId: p.InstanceID, State: "missing", Listens: map[string]string{}}
		if l != nil {
			for _, d := range ha.processes(l, opts) {
				if d.Role == p.Role {
					pi.Listens = d.Listens
				}
			}
		}
		if item, err := h.servers.repo.GetInstance(ctx, p.InstanceID); err == nil {
			pi.InstanceName = item.Name
			pi.Command = item.StartCommand
			pi.AutoStart, pi.AutoRestart, pi.StopTimeout = item.AutoStart, item.AutoRestart, item.StopTimeout
			if item.Edges.User != nil {
				pi.OwnerName = displayUserName(item.Edges.User)
			}
			if item.LastStopTime != nil {
				pi.StopTime = timestamppb.New(*item.LastStopTime)
			}
			pi.State = GameStateStopped
			if item.Maintenance {
				pi.State = GameStateMaintenance
			}
			if core, ok := h.instances.instance.Get(p.InstanceID); ok && core.Running() {
				pi.State = GameStateRunning
				pi.Pid = int32(core.PID())
				if t, ok := core.StartTime(); ok {
					pi.StartTime = timestamppb.New(t)
				}
			}
			if pending := h.pendingState(s.ID, p.Role); pending != "" {
				pi.State = pending
			}
		}
		info.Processes = append(info.Processes, pi)
	}
	for _, id := range h.runningTaskIDs(s.ID) {
		if t := h.taskInfo(id); t != nil {
			info.RunningTasks = append(info.RunningTasks, t)
		}
	}
}

func (h *GameHostingUsecase) pendingState(serverID, role string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.pending[serverID+"/"+role]
}

// ConsoleCore 返回托管进程的控制台（应用实例的伪终端）。
func (h *GameHostingUsecase) ConsoleCore(ctx context.Context, serverID, role string) (*servercore.Server, error) {
	s, err := h.servers.Get(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if s.Mode != entgameserver.ModeHosted {
		return nil, ErrGameNotHosted
	}
	if role == "" {
		role = "main"
	}
	id := processInstanceID(s, role)
	if id == "" {
		return nil, ErrGameServerInvalid
	}
	_, core, err := h.instanceCore(ctx, id)
	return core, err
}

// ClearConsole 清空托管进程控制台的输出记录（与应用实例的「清屏」相同：重新连接时不再回放旧输出）。
func (h *GameHostingUsecase) ClearConsole(ctx context.Context, serverID, role string) error {
	core, err := h.ConsoleCore(ctx, serverID, role)
	if err != nil {
		return err
	}
	core.ClearLogs()
	return nil
}

// Instances 托管进程所复用的应用实例用例（控制台 WebSocket）。
func (h *GameHostingUsecase) Instances() *InstanceUsecase { return h.instances }

// ---- 概览 ----

// gameStatusDetail 是 MGP status 里概览要用的部分。
type gameStatusDetail struct {
	Health []struct {
		Name      string  `json:"name"`
		OK        bool    `json:"ok"`
		Detail    string  `json:"detail"`
		LatencyMs float64 `json:"latencyMs"`
	} `json:"health"`
	// Saves 存档队列（服务端有存档队列时才有）
	Saves *struct {
		Waiting  int `json:"waiting"`
		Capacity int `json:"capacity"`
	} `json:"saves"`
	Database struct {
		Migration int `json:"migration"`
	} `json:"database"`
}

// Overview 进程占用、实时 status 与状态探测。
func (h *GameHostingUsecase) Overview(ctx context.Context, id string) (*v1.GameServerOverview, error) {
	s, err := h.servers.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &v1.GameServerOverview{}
	if cores, err := gcpu.CountsWithContext(ctx, true); err == nil {
		out.CpuCores = int32(cores)
	}
	if vm, err := gmem.VirtualMemoryWithContext(ctx); err == nil {
		out.MemoryTotal = vm.Total
	}
	var l *gameHostLayout
	var opts *gameHostingOptions
	var hostedPIDs []int32
	if s.Mode == entgameserver.ModeHosted {
		if ha, ok := hostAdapterOf(s.Game); ok {
			opts = hostingOptionsOf(s)
			l, _ = h.layoutOf(s, ha, opts)
		}
		for _, p := range s.Processes {
			ps := &v1.GameServerProcessStats{Role: p.Role, State: GameStateStopped}
			core, ok := h.instances.instance.Get(p.InstanceID)
			if ok && core.Running() && core.PID() > 0 {
				ps.State = GameStateRunning
				ps.Pid = int32(core.PID())
				if t, ok := core.StartTime(); ok {
					ps.StartTime = timestamppb.New(t)
				}
				procs := instanceStats.processTree(ctx, p.InstanceID, int32(core.PID()))
				ps.ProcessCount = int32(len(procs))
				for _, pr := range procs {
					hostedPIDs = append(hostedPIDs, pr.Pid)
					if pct, err := pr.PercentWithContext(ctx, 0); err == nil {
						ps.CpuPercent += pct
					}
					if mi, err := pr.MemoryInfoWithContext(ctx); err == nil && mi != nil {
						ps.MemoryBytes += mi.RSS
					}
				}
			} else if !ok {
				if _, err := h.servers.repo.GetInstance(ctx, p.InstanceID); gen.IsNotFound(err) {
					ps.State = "missing"
				}
			}
			if pending := h.pendingState(s.ID, p.Role); pending != "" {
				ps.State = pending
			}
			out.Processes = append(out.Processes, ps)
		}
	}
	// 托管：直接探测监听端口（UDP 没有连接，看托管进程是否绑定了这个端口）
	if l != nil {
		for _, p := range l.Probes {
			probe := &v1.GameServerProbe{Key: p.Key, Params: map[string]string{"listen": p.Listen, "network": p.Network}}
			if p.Network == "udp" {
				if bound, err := netprobe.UDPBound(ctx, p.Listen, hostedPIDs); err != nil {
					probe.State, probe.Error = "fail", err.Error()
				} else if bound {
					probe.State = "ok"
				} else {
					probe.State = "fail"
				}
			} else if d, err := netprobe.TCP(ctx, p.Listen, 2*time.Second); err == nil {
				probe.State, probe.LatencyMs = "ok", float64(d.Microseconds())/1000
			} else {
				probe.State, probe.Error = "fail", err.Error()
			}
			out.Probes = append(out.Probes, probe)
		}
	}
	// MGP status：在线、注册、数据库、资源服务器、存档队列
	if MGPConfigured(s) {
		start := time.Now()
		st, err := h.servers.Status(ctx, s)
		probe := &v1.GameServerProbe{Key: "mgp", Params: map[string]string{"endpoint": s.MgpEndpoint}}
		if err != nil {
			out.StatusError = err.Error()
			probe.State, probe.Error = "fail", err.Error()
			out.Probes = append(out.Probes, probe)
		} else {
			probe.State = "ok"
			probe.LatencyMs = float64(s.ProbeLatencyMs)
			if probe.LatencyMs == 0 {
				probe.LatencyMs = float64(time.Since(start).Microseconds()) / 1000
			}
			out.Probes = append(out.Probes, probe)
			out.Status = JSONValue(st.Raw)
			var detail gameStatusDetail
			_ = json.Unmarshal(st.Raw, &detail)
			for _, hc := range detail.Health {
				p := &v1.GameServerProbe{Key: hc.Name, LatencyMs: hc.LatencyMs, Params: map[string]string{"detail": hc.Detail}}
				if hc.Name == "database" {
					p.Params["migration"] = itoa(detail.Database.Migration)
				}
				if hc.OK {
					p.State = "ok"
				} else {
					p.State, p.Error = "fail", hc.Detail
				}
				out.Probes = append(out.Probes, p)
			}
			if sv := detail.Saves; sv != nil {
				saves := &v1.GameServerProbe{Key: "saves", State: "ok", Params: map[string]string{"waiting": itoa(sv.Waiting), "capacity": itoa(sv.Capacity)}}
				if sv.Capacity > 0 && sv.Waiting*2 >= sv.Capacity {
					saves.State = "warn"
				}
				out.Probes = append(out.Probes, saves)
			}
		}
	} else {
		out.Probes = append(out.Probes, &v1.GameServerProbe{Key: "mgp", State: "pending"})
	}
	// 托管的资源服务器：直接读 /health
	if opts != nil && opts.ResourceServer && opts.ResourceListen != "" {
		if v, _, err := netprobe.GetJSON(ctx, "http://"+netprobe.DialAddr(opts.ResourceListen)+"/health", 3*time.Second); err == nil {
			if pv := anyValue(v); pv != nil {
				out.ResourceHealth = pv
			}
		}
	}
	return out, nil
}

// ---- 任务 ----

func (h *GameHostingUsecase) isBusy(serverID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.busy[serverID] != ""
}

// acquire 占用服务器的独占任务位；返回释放函数。
func (h *GameHostingUsecase) acquire(serverID, taskID string, resource bool) (func(), bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.busy
	if resource {
		m = h.resBusy
	}
	if m[serverID] != "" {
		return nil, false
	}
	m[serverID] = taskID
	return func() {
		h.mu.Lock()
		if m[serverID] == taskID {
			delete(m, serverID)
		}
		h.mu.Unlock()
	}, true
}

func (h *GameHostingUsecase) runningTaskIDs(serverID string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	if id := h.busy[serverID]; id != "" {
		out = append(out, id)
	}
	if id := h.resBusy[serverID]; id != "" {
		out = append(out, id)
	}
	return out
}

// 蓝色星原服务端（AzurPromilia server，Go 模块 blue_loli）的托管驱动。以下约定全部来自服务端源码：
//   - cmd/azurpromilia：`azurpromilia-server -config <file>` 启动，`azurpromilia-server mgp keygen` 生成 MGP 密钥；
//     收到 Ctrl+C / SIGTERM（signal.NotifyContext）后关闭 SDK 与 MGP 的 HTTP（app.shutdownTimeout 5 秒）和网关，
//     各玩家 actor 保存改动（单次落库 game.dbTimeout 10 秒，各 actor 同时进行），最后关闭数据库；
//   - config/config.go：配置结构与缺省值（Default），未写的字段取缺省、未知字段忽略；log.directory、resource_path、
//     data_path、database.path 的相对路径相对配置文件所在目录；mgp.key_id 或 mgp.secret 非空才开 MGP；
//     gateway.tcp_listen 为空则不开 TCP；
//   - app.Version：构建时用 -ldflags "-X blue_loli/app.Version=..." 注入的版本；
//   - pkg/log：日志按模块写 <log.directory>/<app|gateway|game|sdk|packet>.log（slog JSONL）；
//   - db：database.driver 为 sqlite（WAL，database.path）或 postgres（database.dsn，外部数据库不在备份范围内）；运行中写入的只有数据库与日志，res（客户端导出资源）与 data（手写规则；
//     data/hotupdate 是本地 CDN 的官方热更新文件，只整套替换）随服务端版本更换，不在备份范围内。

const (
	azurModule     = "blue_loli"
	azurMainPath   = "blue_loli/cmd/azurpromilia"
	azurVersionVar = "blue_loli/app.Version"
	azurExecutable = "azurpromilia-server"
	azurConfigFile = "config.json"
	azurTemplate   = "config.example.json"
	// azurStopTimeout HTTP 关闭 5 秒 + 玩家存档 10 秒，另留 15 秒余量。
	azurStopTimeout = 5 + 10 + 15
)

// azurListens 配置里的监听：角色键、配置路径、网络与缺省值（config.Default）。
var azurListens = []struct {
	role, path, network, def string
}{
	{"kcp", "gateway.kcp_listen", "udp", "127.0.0.1:20002"},
	{"tcp", "gateway.tcp_listen", "tcp", "127.0.0.1:20002"},
	{"sdk", "sdk.listen", "tcp", "127.0.0.1:20001"},
	{"mgp", "mgp.listen", "tcp", "127.0.0.1:20003"},
}

var azurLogModules = []string{"app", "gateway", "game", "sdk", "packet"}

// azurResourceDirs gdconf.Init 要求资源目录下存在的子目录；表在 Excel 下。
var azurResourceDirs = []string{"Excel", "Config", "Localization"}

type azurpromiliaHosting struct {
	h *GameHostingUsecase
}

func (a *azurpromiliaHosting) Capabilities() []string {
	return []string{"console", "files", "logs", "settings", "update", "backup"}
}

func (a *azurpromiliaHosting) Spec() GameHostingSpec {
	listens := make([]string, 0, len(azurListens))
	for _, k := range azurListens {
		listens = append(listens, k.role)
	}
	return GameHostingSpec{
		Roles: []*v1.GameAdapterRole{
			{Key: "main", Executable: azurExecutable, Listens: listens},
		},
		ConfigFile:  azurConfigFile,
		LogModules:  azurLogModules,
		BackupScope: []string{azurConfigFile, "database"},
	}
}

func (a *azurpromiliaHosting) State(ctx context.Context, s *gen.GameServer) string {
	return a.h.processState(s, "main")
}

func (a *azurpromiliaHosting) Describe(ctx context.Context, s *gen.GameServer, info *v1.GameServerInfo) {
	a.h.describe(ctx, s, info)
}

func (a *azurpromiliaHosting) configKeys() gameHostConfigKeys {
	return gameHostConfigKeys{
		MGPKeyID:        "mgp.key_id",
		MGPSecret:       "mgp.secret",
		MomokoURL:       "momoko.url",
		MomokoAppID:     "momoko.app_id",
		MomokoAppSecret: "momoko.app_secret",
		Pay: &gameHostPayKeys{
			MerchantPrivateKey: "pay.merchant_private_key",
			PlatformPublicKey:  "pay.platform_public_key",
		},
	}
}

func (a *azurpromiliaHosting) loadLayout(dir, configFile string) (*gameHostLayout, error) {
	if configFile == "" {
		configFile = azurConfigFile
	}
	l := &gameHostLayout{Dir: dir, ConfigFile: configFile, ConfigPath: filepath.Join(dir, configFile)}
	raw, err := os.ReadFile(l.ConfigPath)
	if err != nil {
		return nil, err
	}
	doc, err := jsondoc.Parse(raw)
	if err != nil {
		return nil, err
	}
	a.fillLayout(l, doc)
	return l, nil
}

func (a *azurpromiliaHosting) fillLayout(l *gameHostLayout, doc *jsondoc.Object) {
	l.Doc = doc
	l.Listens = map[string]string{}
	for _, k := range azurListens {
		l.Listens[k.role] = docString(doc, k.path, k.def)
	}
	l.MGPKeyID = docString(doc, "mgp.key_id", "")
	l.MGPSecret = docString(doc, "mgp.secret", "")
	l.DataDir = l.relPath(docString(doc, "data_path", "data"))
	l.ResDir = l.relPath(docString(doc, "resource_path", "res"))
	l.LogDir = l.relPath(docString(doc, "log.directory", "log"))
	l.LogFile = docBool(doc, "log.file", true)
	l.DBDriver = docString(doc, "database.driver", "sqlite")
	if l.DBDriver == "sqlite" {
		l.DBPath = l.relPath(docString(doc, "database.path", "azur.sqlite"))
	}
	l.Probes = nil
	for _, k := range azurListens {
		if k.role != "mgp" && l.Listens[k.role] != "" {
			l.Probes = append(l.Probes, gameHostProbe{Key: k.role, Network: k.network, Listen: l.Listens[k.role]})
		}
	}
	l.BackupDirs = nil
	l.StopTimeout = azurStopTimeout
	l.Executable = filepath.Join(l.Dir, exeName(azurExecutable))
}

func (a *azurpromiliaHosting) checkBuild(path string) *v1.GameServerBuildInfo {
	return checkGoBuild(path, azurModule, azurMainPath, azurVersionVar)
}

func (a *azurpromiliaHosting) resolveBuildPath(dir, path string) string {
	return resolveExecutablePath(dir, path, azurExecutable)
}

// countTopFiles 目录下（不含子目录）某个扩展名的文件数。
func countTopFiles(dir, ext string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ext) {
			n++
		}
	}
	return n, nil
}

// azurResourcesCheck 客户端导出资源：三个子目录都在，表数为 Excel 下的 JSON 文件数。
func azurResourcesCheck(root string) *v1.GameServerCheck {
	for _, d := range azurResourceDirs {
		st, err := os.Stat(filepath.Join(root, d))
		if err == nil && !st.IsDir() {
			err = fmt.Errorf("%s is not a directory", d)
		}
		if err != nil {
			return hostCheck("resources", "fail", map[string]string{"path": root}, err)
		}
	}
	n, err := countTopFiles(filepath.Join(root, "Excel"), ".json")
	if err != nil || n == 0 {
		return hostCheck("resources", "fail", map[string]string{"path": root}, err)
	}
	return hostCheck("resources", "ok", map[string]string{"path": root, "files": strconv.Itoa(n)}, nil)
}

// detect 识别服务端目录：可执行文件、配置、数据库、资源与手写规则、密钥、客户端应用凭据、端口占用。
func (a *azurpromiliaHosting) detect(ctx context.Context, dir, configFile string, listens map[string]string, selfID string) (*v1.DetectGameServerDirResponse, error) {
	out := &v1.DetectGameServerDirResponse{Listens: map[string]string{}}
	dir = strings.TrimSpace(dir)
	if dir == "" || !filepath.IsAbs(dir) {
		out.Checks = append(out.Checks, hostCheck("dir", "fail", map[string]string{"dir": dir}, errors.New("absolute path required")))
		return out, nil
	}
	dir = filepath.Clean(dir)
	out.InstallDir = dir
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		out.Checks = append(out.Checks, hostCheck("dir", "fail", map[string]string{"dir": dir}, err))
		return out, nil
	}
	out.Build = a.checkBuild(filepath.Join(dir, exeName(azurExecutable)))
	out.Checks = append(out.Checks, executableCheck(out.Build))
	l, doc, ok := detectConfig(out, dir, configFile, azurConfigFile, azurTemplate)
	if !ok {
		return out, nil
	}
	a.fillLayout(l, doc)
	switch l.DBDriver {
	case "sqlite":
		db := map[string]string{"driver": "sqlite", "path": l.DBPath}
		if st, err := os.Stat(l.DBPath); err == nil {
			db["size"] = strconv.FormatInt(st.Size(), 10)
			out.Checks = append(out.Checks, hostCheck("database", "ok", db, nil))
		} else {
			out.Checks = append(out.Checks, hostCheck("database", "warn", db, nil))
		}
	default:
		db := map[string]string{"driver": l.DBDriver}
		if u, err := url.Parse(docString(doc, "database.dsn", "")); err == nil && u.Host != "" {
			db["host"] = u.Host
		}
		out.Checks = append(out.Checks, hostCheck("database", "ok", db, nil))
	}
	out.Checks = append(out.Checks, azurResourcesCheck(l.ResDir))
	if n, err := countTopFiles(l.DataDir, ".json"); err == nil && n > 0 {
		out.Checks = append(out.Checks, hostCheck("data", "ok", map[string]string{"path": l.DataDir, "files": strconv.Itoa(n)}, nil))
	} else {
		out.Checks = append(out.Checks, hostCheck("data", "fail", map[string]string{"path": l.DataDir}, err))
	}
	out.MgpKeyPresent = l.MGPKeyID != "" && l.MGPSecret != ""
	out.MgpKeyId = l.MGPKeyID
	if out.MgpKeyPresent {
		out.Checks = append(out.Checks, hostCheck("mgpKey", "ok", map[string]string{"keyId": l.MGPKeyID}, nil))
	} else {
		out.Checks = append(out.Checks, hostCheck("mgpKey", "pending", nil, nil))
	}
	keys := a.configKeys()
	if appID := docString(doc, keys.MomokoAppID, ""); appID != "" && docString(doc, keys.MomokoAppSecret, "") != "" {
		out.Checks = append(out.Checks, hostCheck("momokoApp", "ok", map[string]string{"appId": appID}, nil))
	} else {
		out.Checks = append(out.Checks, hostCheck("momokoApp", "pending", nil, nil))
	}
	for _, k := range azurListens {
		out.Listens[k.role] = l.Listens[k.role]
		if v := strings.TrimSpace(listens[k.role]); v != "" {
			out.Listens[k.role] = v
		}
	}
	selfRunning := selfID != "" && a.h.serverRunning(ctx, selfID)
	for _, k := range azurListens {
		addr := out.Listens[k.role]
		if addr == "" {
			continue
		}
		params := map[string]string{"role": k.role, "listen": addr}
		free := netprobe.Free
		if k.network == "udp" {
			free = netprobe.FreeUDP
		}
		switch {
		case !validListen(addr):
			out.Checks = append(out.Checks, hostCheck("port", "fail", params, errors.New("invalid listen address")))
		case selfRunning:
			out.Checks = append(out.Checks, hostCheck("port", "pending", params, nil))
		default:
			if err := free(addr); err != nil {
				out.Checks = append(out.Checks, hostCheck("port", "warn", params, err))
			} else {
				out.Checks = append(out.Checks, hostCheck("port", "ok", params, nil))
			}
		}
	}
	out.Ok = checksOK(out.Checks)
	return out, nil
}

// configure 写服务端配置：不存在时从模板复制，写入监听地址与 MGP 密钥（其余字段原样保留）。
func (a *azurpromiliaHosting) configure(dir string, spec *v1.GameServerHostedSpec, keyID, secret string) (*gameHostLayout, error) {
	configFile := firstNonEmpty(spec.ConfigFile, azurConfigFile)
	path := filepath.Join(dir, configFile)
	doc, err := readConfigOrTemplate(dir, path, firstNonEmpty(spec.ConfigTemplate, azurTemplate))
	if err != nil {
		return nil, err
	}
	for _, k := range azurListens {
		v := strings.TrimSpace(spec.Listens[k.role])
		if v == "" {
			continue
		}
		if !validListen(v) {
			return nil, fmt.Errorf("invalid listen address %q", v)
		}
		if err := doc.Assign(k.path, v); err != nil {
			return nil, err
		}
	}
	if keyID != "" {
		keys := a.configKeys()
		if err := doc.Assign(keys.MGPKeyID, keyID); err != nil {
			return nil, err
		}
		if err := doc.Assign(keys.MGPSecret, secret); err != nil {
			return nil, err
		}
	}
	if err := writeConfigDoc(dir, path, doc); err != nil {
		return nil, err
	}
	l := &gameHostLayout{Dir: dir, ConfigFile: configFile, ConfigPath: path}
	a.fillLayout(l, doc)
	return l, nil
}

// processes 只有游戏服务端一个进程；Ctrl+C 停服时它保存全部玩家后退出。
func (a *azurpromiliaHosting) processes(l *gameHostLayout, opts *gameHostingOptions) []gameHostProcess {
	listens := map[string]string{}
	for _, k := range azurListens {
		if l.Listens[k.role] == "" || (k.role == "mgp" && l.MGPKeyID == "" && l.MGPSecret == "") {
			continue
		}
		listens[k.role] = l.Listens[k.role]
	}
	return []gameHostProcess{{
		Role:        "main",
		Command:     exeName(azurExecutable) + " -config " + quoteArg(l.ConfigFile),
		StopCommand: ctrlC,
		StopTimeout: l.StopTimeout,
		Listens:     listens,
	}}
}

// settingsSchema 配置字段的提示（config.Config 的结构；取值范围取自各包启动时的校验：pkg/log、db.Open、
// transport.ListenKCP、gateway.New、game.New、account.New、sdk.New、mgp.New）。服务端只在启动时读取配置，全部修改都要重启生效。
func (a *azurpromiliaHosting) settingsSchema() []*v1.GameSettingsSection {
	return []*v1.GameSettingsSection{
		{Key: "gateway", Fields: []*v1.GameSettingsField{
			gsField("gateway.kcp_listen", "listen", gsRequired),
			gsField("gateway.tcp_listen", "listen"),
			gsField("gateway.login_timeout_seconds", "int", gsRange(1, 0)),
			gsField("gateway.idle_timeout_seconds", "int", gsRange(1, 0)),
			gsField("gateway.send_queue", "int", gsRange(1, 0)),
			gsField("gateway.compress", "bool"),
			gsField("gateway.crc_rand_index", "int", gsRange(0, 4294967295)),
			gsField("gateway.kcp.interval", "int", gsRange(10, 5000)),
			gsField("gateway.kcp.mtu", "int", gsRange(50, 1500)),
			gsField("gateway.kcp.send_window", "int", gsRange(1, 0)),
			gsField("gateway.kcp.recv_window", "int", gsRange(1, 0)),
			gsField("gateway.kcp.close_flush_ms", "int", gsRange(1, 0)),
			gsField("gateway.kcp.frame_queue", "int", gsRange(1, 0)),
		}},
		{Key: "sdk", Fields: []*v1.GameSettingsField{
			gsField("sdk.listen", "listen", gsRequired),
			gsField("sdk.server.addr", "string", gsRequired),
			gsField("sdk.server.port", "int", gsRange(1, 65535)),
			gsField("sdk.server.bak_gate", "string"),
			gsField("sdk.server.id", "int"),
			gsField("sdk.server.tag", "string"),
			gsField("sdk.cdn", "url", gsRequired),
			gsField("sdk.cdn_bak", "list"),
			gsField("sdk.release_hot", "string", gsRequired),
			gsField("sdk.latest_version", "string"),
			gsField("sdk.launch_key", "secret", gsRequired),
			gsField("sdk.app_id", "string", gsRequired),
			gsField("sdk.app_key", "secret", gsRequired),
			gsField("sdk.password_key", "secret", gsRequired),
			gsField("sdk.token_ttl_hours", "int", gsRange(1, 0)),
			gsField("sdk.mail_code_ttl_seconds", "int", gsRange(1, 0)),
		}},
		{Key: "zone", Fields: []*v1.GameSettingsField{
			gsField("game.zone_id", "int", gsRange(0, 4294967295)),
			gsField("game.time_zone", "int", gsRange(-12, 14)),
		}},
		{Key: "game", Fields: []*v1.GameSettingsField{
			gsField("game.save_interval_seconds", "int", gsRange(1, 0)),
			gsField("game.offline_retention_seconds", "int", gsRange(1, 0)),
			gsField("game.mailbox", "int", gsRange(1, 0)),
		}},
		{Key: "momoko", Fields: []*v1.GameSettingsField{
			gsField("momoko.url", "url"),
			gsField("momoko.app_id", "string"),
			gsField("momoko.app_secret", "secret"),
		}},
		{Key: "pay", Fields: []*v1.GameSettingsField{
			gsField("pay.merchant_private_key", "secret"),
			gsField("pay.platform_public_key", "string"),
		}},
		{Key: "mgp", Fields: []*v1.GameSettingsField{
			gsField("mgp.listen", "listen"),
			gsField("mgp.key_id", "string"),
			gsField("mgp.secret", "secret"),
			gsField("mgp.request_days", "int", gsRange(1, 0)),
		}},
		{Key: "database", Fields: []*v1.GameSettingsField{
			gsField("database.driver", "enum", gsOptions("sqlite", "postgres")),
			gsField("database.path", "path"),
			gsField("database.dsn", "secret"),
			gsField("database.max_open_connections", "int", gsRange(2, 1024)),
			gsField("database.max_idle_connections", "int", gsRange(1, 1024)),
			gsField("database.busy_timeout_seconds", "int", gsRange(1, 3600)),
		}},
		{Key: "paths", Fields: []*v1.GameSettingsField{
			gsField("resource_path", "path", gsRequired),
			gsField("data_path", "path", gsRequired),
		}},
		{Key: "log", Fields: []*v1.GameSettingsField{
			gsField("log.level", "enum", gsOptions("debug", "info", "warn", "error")),
			gsField("log.directory", "path"),
			gsField("log.console", "bool"),
			gsField("log.file", "bool"),
			gsField("log.max_size_mb", "int", gsRange(1, 0)),
			gsField("log.max_backups", "int", gsRange(1, 0)),
			gsField("log.packet_bodies", "bool"),
			gsField("log.packet_blacklist", "list"),
		}},
	}
}

const gameBackupDir = gameHostingDir + "/backups"

// 备份文件里放在服务端目录之外的数据库的位置。
const gameBackupExternalDB = "_external/database/"

// backupPlan 备份范围（适配器的布局决定）：配置文件、驱动给出的目录、SQLite 数据库（一致性快照）。
type backupPlan struct {
	// Paths 相对服务端目录打包的文件或目录（目录以 / 结尾）
	Paths []string
	// DBPath SQLite 数据库的绝对路径（空表示不备份数据库文件）
	DBPath string
	// DBName 数据库在备份里的位置
	DBName string
	// Notes 说明码：database_external（PostgreSQL 数据库不在备份范围内）
	Notes []string
}

func relInside(base, path string) (string, bool) {
	rel, err := filepath.Rel(base, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func planBackup(l *gameHostLayout) backupPlan {
	p := backupPlan{}
	if rel, ok := relInside(l.Dir, l.ConfigPath); ok {
		p.Paths = append(p.Paths, rel)
	}
	for _, d := range l.BackupDirs {
		if rel, ok := relInside(l.Dir, d); ok {
			p.Paths = append(p.Paths, rel+"/")
		}
	}
	switch {
	case l.DBDriver == "sqlite" && l.DBPath != "":
		p.DBPath = l.DBPath
		if rel, ok := relInside(l.Dir, l.DBPath); ok {
			p.DBName = rel
		} else {
			p.DBName = gameBackupExternalDB + filepath.Base(l.DBPath)
		}
	case l.DBDriver != "sqlite":
		p.Notes = append(p.Notes, "database_external")
	}
	return p
}

// scope 记录在备份上的范围：打包的路径 + 数据库位置（外部数据库为 external:<绝对路径>）。
func (p backupPlan) scope() []string {
	out := append([]string(nil), p.Paths...)
	if p.DBPath != "" {
		if strings.HasPrefix(p.DBName, gameBackupExternalDB) {
			out = append(out, "external:"+p.DBPath)
		} else {
			out = append(out, p.DBName)
		}
	}
	return out
}

func toBackupInfo(b *gen.GameServerBackup) *v1.GameServerBackupInfo {
	out := &v1.GameServerBackupInfo{
		Id:           b.ID,
		Trigger:      string(b.Trigger),
		Scope:        b.Scope,
		Size:         b.Size,
		State:        string(b.State),
		Note:         b.Note,
		Error:        b.Error,
		OperatorName: b.OperatorName,
		CreateTime:   timestamppb.New(b.CreateTime),
		FileName:     filepath.Base(b.Path),
	}
	if b.Path != "" {
		if st, err := os.Stat(b.Path); err == nil && !st.IsDir() {
			out.Exists = true
		}
	}
	return out
}

// runBackup 做一次备份：SQLite 用 VACUUM INTO 做一致性快照（运行中也不阻塞写者），再与配置和驱动给出的目录一起打包。
// 自动备份的保留份数由调用方在流程结束后清理（回档时不能在解压前删掉要恢复的那份）。
func (h *GameHostingUsecase) runBackup(ctx context.Context, s *gen.GameServer, l *gameHostLayout, opts *gameHostingOptions, trigger, note string, r task.Reporter) (*gen.GameServerBackup, error) {
	plan := planBackup(l)
	uid, name := h.actor(ctx)
	b := &gen.GameServerBackup{
		ServerID:     s.ID,
		Trigger:      entbackup.Trigger(trigger),
		Scope:        plan.scope(),
		State:        entbackup.StateRunning,
		Note:         note,
		OperatorID:   uid,
		OperatorName: name,
	}
	b, err := h.servers.repo.CreateBackup(ctx, b)
	if err != nil {
		return nil, ErrSystem(err)
	}
	now := time.Now()
	dir := filepath.Join(s.InstallDir, filepath.FromSlash(gameBackupDir))
	b.Path = filepath.Join(dir, fmt.Sprintf("%s-%s-%s.zip", now.Format("20060102-150405"), trigger, b.ID[:8]))
	fail := func(err error) (*gen.GameServerBackup, error) {
		b.State, b.Error = entbackup.StateFailed, err.Error()
		_ = h.servers.repo.UpdateBackup(context.WithoutCancel(ctx), b)
		h.history(ctx, s.ID, "backup", "create", map[string]string{"backupId": b.ID, "trigger": trigger}, "failed", err.Error())
		return nil, err
	}
	zopt := backupzip.Options{}
	if plan.DBPath != "" {
		if r != nil {
			r.Step(stepTitle("snapshot"), "")
		}
		snap := filepath.Join(s.InstallDir, gameHostingDir, "tmp", b.ID+".sqlite")
		if err := sqlitesnap.Snapshot(ctx, plan.DBPath, snap); err != nil {
			return fail(fmt.Errorf("snapshot: %w", err))
		}
		defer os.Remove(snap)
		skip := map[string]bool{}
		if rel, ok := relInside(l.Dir, plan.DBPath); ok {
			skip[rel] = true
			for _, c := range sqlitesnap.Companions(plan.DBPath) {
				if crel, ok := relInside(l.Dir, c); ok {
					skip[crel] = true
				}
			}
		}
		zopt.Skip = func(rel string) bool { return skip[rel] }
		zopt.Extras = []backupzip.Extra{{Name: plan.DBName, Path: snap}}
	}
	if r != nil {
		r.Step(stepTitle("archive"), "")
		zopt.Progress = func(files int, bytes int64) { r.SetProgress(int64(files), 0, "") }
	}
	paths := make([]string, 0, len(plan.Paths))
	for _, p := range plan.Paths {
		paths = append(paths, strings.TrimSuffix(p, "/"))
	}
	files, size, err := backupzip.Create(ctx, s.InstallDir, paths, b.Path, zopt)
	if err != nil {
		return fail(err)
	}
	b.State, b.Size = entbackup.StateReady, size
	if err := h.servers.repo.UpdateBackup(context.WithoutCancel(ctx), b); err != nil {
		return nil, ErrSystem(err)
	}
	if r != nil {
		r.Log(task.LogSuccess, fmt.Sprintf("backup %s: %d files, %d bytes", filepath.Base(b.Path), files, size))
	}
	h.history(ctx, s.ID, "backup", "create", map[string]string{"backupId": b.ID, "trigger": trigger, "size": fmt.Sprint(size), "files": fmt.Sprint(files)}, "success", "")
	return b, nil
}

// pruneBackups 自动备份（定时、更新前、回档前）只保留最新 keep 份；手动备份不自动删除。
func (h *GameHostingUsecase) pruneBackups(ctx context.Context, s *gen.GameServer, keep int) {
	if keep <= 0 {
		return
	}
	items, _, err := h.servers.repo.ListBackups(ctx, s.ID, 0, 0)
	if err != nil {
		return
	}
	n := 0
	for _, b := range items {
		if b.Trigger == entbackup.TriggerManual || b.State != entbackup.StateReady {
			continue
		}
		n++
		if n > keep {
			h.removeBackup(ctx, s, b)
		}
	}
}

func (h *GameHostingUsecase) removeBackup(ctx context.Context, s *gen.GameServer, b *gen.GameServerBackup) {
	if b.Path != "" && h.backupPathAllowed(s, b.Path) {
		_ = os.Remove(b.Path)
	}
	if err := h.servers.repo.DeleteBackup(ctx, b.ID); err != nil {
		h.log.Warnf("delete backup %s: %v", b.ID, err)
	}
}

// backupPathAllowed 只删除 / 读取服务端目录 .momoko/backups 下的文件。
func (h *GameHostingUsecase) backupPathAllowed(s *gen.GameServer, path string) bool {
	dir := filepath.Join(s.InstallDir, filepath.FromSlash(gameBackupDir))
	_, ok := relInside(dir, path)
	return ok
}

// extractBackup 把备份解回服务端目录：数据目录先整体移开（解压成功后删除，失败时移回），
// SQLite 的 -wal / -shm 先删除，避免旧日志被重放到恢复的数据库上。
func (h *GameHostingUsecase) extractBackup(ctx context.Context, s *gen.GameServer, l *gameHostLayout, b *gen.GameServerBackup) error {
	if b.State != entbackup.StateReady || !h.backupPathAllowed(s, b.Path) {
		return response.BadRequest("备份不可用")
	}
	if _, err := backupzip.Entries(b.Path); err != nil {
		return fmt.Errorf("backup archive: %w", err)
	}
	trash := filepath.Join(s.InstallDir, gameHostingDir, "tmp", "restore-"+time.Now().Format("20060102-150405"))
	type moved struct{ from, to string }
	var moves []moved
	undo := func() {
		for _, m := range moves {
			_ = os.RemoveAll(m.from)
			_ = os.Rename(m.to, m.from)
		}
	}
	var externalDB string
	for _, sc := range b.Scope {
		switch {
		case strings.HasPrefix(sc, "external:"):
			externalDB = strings.TrimPrefix(sc, "external:")
			for _, c := range sqlitesnap.Companions(externalDB) {
				_ = os.Remove(c)
			}
		case strings.HasSuffix(sc, "/"):
			src := filepath.Join(s.InstallDir, filepath.FromSlash(strings.TrimSuffix(sc, "/")))
			if _, err := os.Stat(src); err != nil {
				continue
			}
			dst := filepath.Join(trash, filepath.FromSlash(strings.TrimSuffix(sc, "/")))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				undo()
				return err
			}
			if err := os.Rename(src, dst); err != nil {
				undo()
				return err
			}
			moves = append(moves, moved{from: src, to: dst})
		default:
			path := filepath.Join(s.InstallDir, filepath.FromSlash(sc))
			for _, c := range sqlitesnap.Companions(path) {
				_ = os.Remove(c)
			}
		}
	}
	if _, err := backupzip.Extract(ctx, b.Path, s.InstallDir); err != nil {
		undo()
		return err
	}
	if externalDB != "" {
		src := filepath.Join(s.InstallDir, filepath.FromSlash(gameBackupExternalDB+filepath.Base(externalDB)))
		if err := copyFile(src, externalDB); err != nil {
			undo()
			return err
		}
		_ = os.RemoveAll(filepath.Join(s.InstallDir, "_external"))
	}
	_ = os.RemoveAll(trash)
	h.forgetLayout(s.ID)
	return nil
}

// ListBackups 备份列表、范围与定时策略。
func (h *GameHostingUsecase) ListBackups(ctx context.Context, req *v1.ListGameServerBackupsRequest) (*v1.ListGameServerBackupsResponse, error) {
	s, _, l, opts, err := h.hosted(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	page, size := int(req.Page), int(req.PageSize)
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	items, total, err := h.servers.repo.ListBackups(ctx, s.ID, (page-1)*size, size)
	if err != nil {
		return nil, ErrSystem(err)
	}
	plan := planBackup(l)
	out := &v1.ListGameServerBackupsResponse{
		Total:  int32(total),
		Policy: h.policyInfo(ctx, s, opts),
		Scope:  plan.scope(),
		Notes:  plan.Notes,
		Dir:    gameBackupDir,
	}
	for _, b := range items {
		out.Items = append(out.Items, toBackupInfo(b))
	}
	if all, _, err := h.servers.repo.ListBackups(ctx, s.ID, 0, 0); err == nil {
		for _, b := range all {
			out.TotalSize += b.Size
		}
	}
	return out, nil
}

func (h *GameHostingUsecase) policyInfo(ctx context.Context, s *gen.GameServer, opts *gameHostingOptions) *v1.GameServerBackupPolicy {
	p := opts.Backup
	out := &v1.GameServerBackupPolicy{Enabled: p.Enabled, IntervalHours: int32(p.IntervalHours), Keep: int32(p.Keep)}
	if p.LastRun != nil {
		out.LastRunTime = timestamppb.New(*p.LastRun)
	}
	if p.Enabled {
		base := time.Now()
		if p.LastRun != nil {
			base = *p.LastRun
		}
		out.NextRunTime = timestamppb.New(base.Add(time.Duration(p.IntervalHours) * time.Hour))
	}
	return out
}

// CreateBackup 立即备份（后台任务）。
func (h *GameHostingUsecase) CreateBackup(ctx context.Context, req *v1.CreateGameServerBackupRequest) (string, error) {
	s, _, l, opts, err := h.hosted(ctx, req.Id)
	if err != nil {
		return "", err
	}
	note := strings.TrimSpace(req.Note)
	if len([]rune(note)) > 200 {
		note = string([]rune(note)[:200])
	}
	return h.submitTask(ctx, s, gameTaskBackup, "备份", []string{"snapshot", "archive"}, false, 0, func(ctx context.Context, r task.Reporter) error {
		_, err := h.runBackup(ctx, s, l, opts, "manual", note, r)
		return err
	})
}

// DeleteBackup 删除备份（文件与记录）。
func (h *GameHostingUsecase) DeleteBackup(ctx context.Context, req *v1.DeleteGameServerBackupRequest) error {
	s, err := h.servers.Get(ctx, req.Id)
	if err != nil {
		return err
	}
	b, err := h.servers.repo.GetBackup(ctx, req.BackupId)
	if err != nil || b.ServerID != s.ID {
		return response.BadRequest("备份不存在")
	}
	if b.State == entbackup.StateRunning {
		return ErrGameHostingBusy
	}
	h.removeBackup(ctx, s, b)
	h.history(ctx, s.ID, "backup", "delete", map[string]string{"backupId": b.ID, "file": filepath.Base(b.Path)}, "success", "")
	return nil
}

// RestoreBackup 回档（后台任务）：停止 → 备份当前 → 解压 → 按原状态启动。
func (h *GameHostingUsecase) RestoreBackup(ctx context.Context, req *v1.RestoreGameServerBackupRequest) (string, error) {
	s, _, l, opts, err := h.hosted(ctx, req.Id)
	if err != nil {
		return "", err
	}
	b, err := h.servers.repo.GetBackup(ctx, req.BackupId)
	if err != nil || b.ServerID != s.ID {
		return "", response.BadRequest("备份不存在")
	}
	if b.State != entbackup.StateReady {
		return "", response.BadRequest("备份不可用")
	}
	hist := h.history(ctx, s.ID, "backup", "restore", map[string]string{"backupId": b.ID, "file": filepath.Base(b.Path)}, "running", "")
	return h.submitTask(ctx, s, gameTaskRestore, "回档", []string{"stop", "backup", "extract", "start"}, false, 0, func(ctx context.Context, r task.Reporter) error {
		params := map[string]string{"backupId": b.ID, "file": filepath.Base(b.Path)}
		wasRunning := h.processState(s, "main") == GameStateRunning
		r.Step(stepTitle("stop"), "")
		h.setPending(s.ID, "main", "stopping")
		err := h.stopRoles(ctx, s, "main", false)
		h.setPending(s.ID, "main", "")
		if err != nil {
			h.finishHistory(hist, "failed", err.Error(), params)
			return err
		}
		r.Step(stepTitle("backup"), "")
		cur, err := h.runBackup(ctx, s, l, opts, "restore", "", r)
		if err != nil {
			if wasRunning {
				_ = h.startRoles(ctx, s, "main")
			}
			h.finishHistory(hist, "failed", err.Error(), params)
			return err
		}
		params["previousBackupId"] = cur.ID
		r.Step(stepTitle("extract"), filepath.Base(b.Path))
		if err := h.extractBackup(ctx, s, l, b); err != nil {
			if wasRunning {
				_ = h.startRoles(context.WithoutCancel(ctx), s, "main")
			}
			h.finishHistory(hist, "failed", err.Error(), params)
			return err
		}
		if wasRunning {
			r.Step(stepTitle("start"), "")
			if err := h.startRoles(ctx, s, "main"); err != nil {
				h.finishHistory(hist, "failed", err.Error(), params)
				return err
			}
		}
		h.finishHistory(hist, "success", "", params)
		h.pruneBackups(context.WithoutCancel(ctx), s, opts.Backup.Keep)
		return nil
	})
}

// DownloadBackup 备份文件的下载凭证。
func (h *GameHostingUsecase) DownloadBackup(ctx context.Context, req *v1.DownloadGameServerBackupRequest) (*v1.FileDownload, error) {
	s, err := h.servers.Get(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	b, err := h.servers.repo.GetBackup(ctx, req.BackupId)
	if err != nil || b.ServerID != s.ID || !h.backupPathAllowed(s, b.Path) {
		return nil, response.BadRequest("备份不存在")
	}
	if st, err := os.Stat(b.Path); err != nil || st.IsDir() {
		return nil, ErrFileNotExist
	}
	uid, _ := h.actor(ctx)
	return h.instances.downloads.Issue(uid, Download{Path: b.Path})
}

// UpdateBackupPolicy 定时备份与保留份数。
func (h *GameHostingUsecase) UpdateBackupPolicy(ctx context.Context, req *v1.UpdateGameServerBackupPolicyRequest) (*v1.GameServerBackupPolicy, error) {
	s, _, _, opts, err := h.hosted(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if req.IntervalHours < 1 || req.IntervalHours > 24*30 || req.Keep < 1 || req.Keep > 200 {
		return nil, ErrGameServerInvalid
	}
	opts.Backup.Enabled = req.Enabled
	opts.Backup.IntervalHours = int(req.IntervalHours)
	opts.Backup.Keep = int(req.Keep)
	s.Options = opts.encode()
	if _, err := h.servers.repo.Update(ctx, s); err != nil {
		return nil, ErrSystem(err)
	}
	h.history(ctx, s.ID, "backup", "policy", map[string]string{
		"enabled": boolStr(req.Enabled), "intervalHours": itoa(int(req.IntervalHours)), "keep": itoa(int(req.Keep)),
	}, "success", "")
	return h.policyInfo(ctx, s, opts), nil
}

// scheduleLoop 定时备份：每 5 分钟检查一次到期的托管服务器。
func (h *GameHostingUsecase) scheduleLoop() {
	time.Sleep(time.Minute)
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		h.runSchedules()
		<-ticker.C
	}
}

func (h *GameHostingUsecase) runSchedules() {
	ctx := context.Background()
	list, err := h.servers.repo.List(ctx)
	if err != nil {
		return
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	now := time.Now()
	for _, s := range list {
		if s.Mode != entgameserver.ModeHosted || s.InstallDir == "" {
			continue
		}
		opts := hostingOptionsOf(s)
		p := opts.Backup
		if !p.Enabled {
			continue
		}
		if p.LastRun != nil && now.Sub(*p.LastRun) < time.Duration(p.IntervalHours)*time.Hour {
			continue
		}
		if h.isBusy(s.ID) {
			continue
		}
		ha, ok := hostAdapterOf(s.Game)
		if !ok {
			continue
		}
		l, err := h.layoutOf(s, ha, opts)
		if err != nil {
			continue
		}
		opts.Backup.LastRun = &now
		s.Options = opts.encode()
		if _, err := h.servers.repo.Update(ctx, s); err != nil {
			continue
		}
		server, layout, o := s, l, opts
		if _, err := h.submitTask(ctx, server, gameTaskBackup, "定时备份", []string{"snapshot", "archive"}, false, 0, func(ctx context.Context, r task.Reporter) error {
			if _, err := h.runBackup(ctx, server, layout, o, "schedule", "", r); err != nil {
				return err
			}
			h.pruneBackups(context.WithoutCancel(ctx), server, o.Backup.Keep)
			return nil
		}); err != nil {
			h.log.Warnf("schedule backup of %s: %v", s.ID, err)
		}
	}
}

// ---- 专用设置 ----

func configRevision(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:16]
}

// protoPlain 把文档值转成 structpb 能接受的结构（json.Number → float64）。
func protoPlain(v any) any {
	switch t := v.(type) {
	case json.Number:
		if f, err := t.Float64(); err == nil {
			return f
		}
		return t.String()
	case map[string]any:
		for k, x := range t {
			t[k] = protoPlain(x)
		}
		return t
	case []any:
		for i, x := range t {
			t[i] = protoPlain(x)
		}
		return t
	default:
		return v
	}
}

func findField(sections []*v1.GameSettingsSection, key string) *v1.GameSettingsField {
	for _, sec := range sections {
		for _, f := range sec.Fields {
			if f.Key == key {
				return f
			}
		}
	}
	return nil
}

// GetSettings 读取专用设置：整个配置文件的内容（前端按内容展示全部字段）、适配器给的字段提示、原文与版本。
func (h *GameHostingUsecase) GetSettings(ctx context.Context, id string) (*v1.GameServerSettings, error) {
	s, ha, _, opts, err := h.hosted(ctx, id)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(s.InstallDir, opts.ConfigFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, ErrSystem(err)
	}
	doc, err := jsondoc.Parse(raw)
	if err != nil {
		return nil, response.BadRequest("服务端配置不是有效的 JSON：" + err.Error())
	}
	out := &v1.GameServerSettings{
		Sections:   ha.settingsSchema(),
		Values:     anyValue(protoPlain(jsondoc.Plain(doc))),
		Revision:   configRevision(raw),
		Raw:        string(raw),
		ConfigFile: opts.ConfigFile,
		Running:    h.processState(s, "main") == GameStateRunning,
	}
	if st, err := os.Stat(path); err == nil {
		out.ModifiedAt = timestamppb.New(st.ModTime())
	}
	return out, nil
}

// configValue 表单传来的值（structpb 解出的普通结构，数字是 float64）转成配置文档的值：整数写成整数。
func configValue(v any) any {
	switch t := v.(type) {
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1<<53 {
			return json.Number(strconv.FormatInt(int64(t), 10))
		}
		return json.Number(strconv.FormatFloat(t, 'f', -1, 64))
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, x := range t {
			m[k] = configValue(x)
		}
		return jsondoc.FromPlain(m)
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = configValue(x)
		}
		return out
	default:
		return v
	}
}

// deleteConfigPath 删除点分路径上的一项（不存在时什么也不做）。
func deleteConfigPath(doc *jsondoc.Object, path string) {
	parent, key := doc, path
	if i := strings.LastIndex(path, "."); i >= 0 {
		v, ok := doc.Lookup(path[:i])
		if !ok {
			return
		}
		obj, ok := v.(*jsondoc.Object)
		if !ok {
			return
		}
		parent, key = obj, path[i+1:]
	}
	parent.Delete(key)
}

// validConfigPath 点分路径：每一段都不能为空。
func validConfigPath(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	for _, part := range strings.Split(path, ".") {
		if strings.TrimSpace(part) == "" {
			return false
		}
	}
	return true
}

// diffConfig 两份配置的差异：逐个叶子（非对象的值）比较，返回变化的点分路径。
func diffConfig(old, next any, prefix string, out *[]string) {
	oo, ook := old.(*jsondoc.Object)
	no, nok := next.(*jsondoc.Object)
	if ook && nok {
		seen := map[string]bool{}
		for _, k := range append(oo.Keys(), no.Keys()...) {
			if seen[k] {
				continue
			}
			seen[k] = true
			ov, _ := oo.Get(k)
			nv, _ := no.Get(k)
			diffConfig(ov, nv, joinConfigPath(prefix, k), out)
		}
		return
	}
	if ook || nok || !jsondoc.Equal(old, next) {
		if prefix != "" {
			*out = append(*out, prefix)
		}
	}
}

func joinConfigPath(prefix, k string) string {
	if prefix == "" {
		return k
	}
	return prefix + "." + k
}

// sensitiveConfigKey 写进变更记录时不记明文的字段（适配器标为 secret 的，以及名字像密钥的）。
func sensitiveConfigKey(f *v1.GameSettingsField, path string) bool {
	if f != nil && f.Type == "secret" {
		return true
	}
	k := strings.ToLower(path[strings.LastIndex(path, ".")+1:])
	return strings.Contains(k, "secret") || strings.Contains(k, "password") || strings.Contains(k, "token") || k == "dsn"
}

// coerceSetting 把表单值转成配置里的类型。
func coerceSetting(f *v1.GameSettingsField, v any) (any, error) {
	switch f.Type {
	case "int":
		n, ok := v.(float64)
		if !ok || n != math.Trunc(n) {
			return nil, errors.New("integer expected")
		}
		return json.Number(strconv.FormatInt(int64(n), 10)), nil
	case "bool":
		b, ok := v.(bool)
		if !ok {
			return nil, errors.New("boolean expected")
		}
		return b, nil
	case "list":
		arr, ok := v.([]any)
		if !ok {
			return nil, errors.New("list expected")
		}
		out := make([]any, 0, len(arr))
		for _, x := range arr {
			str, ok := x.(string)
			if !ok {
				return nil, errors.New("list of strings expected")
			}
			if str = strings.TrimSpace(str); str != "" {
				out = append(out, str)
			}
		}
		return out, nil
	default:
		str, ok := v.(string)
		if !ok {
			return nil, errors.New("string expected")
		}
		return strings.TrimSpace(str), nil
	}
}

// validateSetting 校验一个字段（取值范围与服务端 config.Load / Validate 一致；必填项不能是空串）。
func validateSetting(f *v1.GameSettingsField, v any, present bool) error {
	if !present {
		// 缺省的字段由服务端取默认值（config.Default）
		return nil
	}
	switch f.Type {
	case "int":
		n, ok := v.(json.Number)
		if !ok {
			return errors.New("integer expected")
		}
		i, err := n.Int64()
		if err != nil {
			return errors.New("integer expected")
		}
		if (f.HasMin && i < f.Min) || (f.HasMax && i > f.Max) {
			return errors.New("out of range")
		}
	case "bool":
		if _, ok := v.(bool); !ok {
			return errors.New("boolean expected")
		}
	case "list":
		arr, ok := v.([]any)
		if !ok {
			return errors.New("list expected")
		}
		for _, x := range arr {
			if _, ok := x.(string); !ok {
				return errors.New("list of strings expected")
			}
		}
	default:
		str, ok := v.(string)
		if !ok {
			return errors.New("string expected")
		}
		if str == "" {
			if f.Required {
				return errors.New("required")
			}
			return nil
		}
		switch f.Type {
		case "enum":
			found := false
			for _, o := range f.Options {
				if o == str {
					found = true
				}
			}
			if !found {
				return errors.New("unknown option")
			}
		case "listen":
			if !validListen(str) {
				return errors.New("host:port expected")
			}
		case "url":
			if !validOrigin(str) {
				return errors.New("absolute http(s) URL expected")
			}
		}
	}
	return nil
}

func settingPreview(f *v1.GameSettingsField, v any, present bool) string {
	if !present {
		return ""
	}
	switch t := v.(type) {
	case string:
		if len([]rune(t)) > 60 {
			return string([]rune(t)[:60]) + "…"
		}
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			parts = append(parts, fmt.Sprint(x))
		}
		return strings.Join(parts, ", ")
	default:
		return fmt.Sprint(v)
	}
}

// SaveSettings 保存专用设置：版本不一致拒绝；表单模式按路径改给出的字段（任何路径都可以，null 删除这一项），
// 原文模式整体替换。适配器认识的字段按提示校验，其余字段按给出的 JSON 类型写入。保存后 Momoko 按新配置刷新接入信息。
func (h *GameHostingUsecase) SaveSettings(ctx context.Context, req *v1.SaveGameServerSettingsRequest) (*v1.SaveGameServerSettingsResponse, error) {
	s, ha, _, opts, err := h.hosted(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if h.isBusy(s.ID) {
		return nil, ErrGameHostingBusy
	}
	path := filepath.Join(s.InstallDir, opts.ConfigFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, ErrSystem(err)
	}
	rev := configRevision(raw)
	if req.Revision != rev {
		return nil, ErrGameSettingsChanged
	}
	old, err := jsondoc.Parse(raw)
	if err != nil {
		return nil, response.BadRequest("服务端配置不是有效的 JSON：" + err.Error())
	}
	schema := ha.settingsSchema()
	var next *jsondoc.Object
	var out []byte
	rawMode := strings.TrimSpace(req.Raw) != ""
	if rawMode {
		next, err = jsondoc.Parse([]byte(req.Raw))
		if err != nil {
			return nil, response.BadRequest("JSON 无效：" + err.Error())
		}
		out = []byte(req.Raw)
		if !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, '\n')
		}
	} else {
		next, _ = jsondoc.Parse(raw)
		if req.Values != nil {
			values := req.Values.AsMap()
			paths := make([]string, 0, len(values))
			for k := range values {
				paths = append(paths, k)
			}
			sort.Strings(paths)
			for _, k := range paths {
				v := values[k]
				if !validConfigPath(k) {
					return nil, response.BadRequest("配置项路径无效：" + k)
				}
				if v == nil {
					deleteConfigPath(next, k)
					continue
				}
				val := configValue(v)
				if f := findField(schema, k); f != nil {
					if val, err = coerceSetting(f, v); err != nil {
						return nil, response.BadRequest("配置项 " + k + " 无效：" + err.Error())
					}
				}
				if err := next.Assign(k, val); err != nil {
					return nil, response.BadRequest("配置项 " + k + " 无效：" + err.Error())
				}
			}
		}
		if out, err = jsondoc.Marshal(next); err != nil {
			return nil, ErrSystem(err)
		}
	}
	// 校验（适配器认识的字段）与差异（整个配置逐个叶子比较）
	for _, sec := range schema {
		for _, f := range sec.Fields {
			nv, nok := next.Lookup(f.Key)
			if err := validateSetting(f, nv, nok); err != nil {
				return nil, response.BadRequest("配置项 " + f.Key + " 无效：" + err.Error())
			}
		}
	}
	params := map[string]string{}
	var changed []string
	diffConfig(old, next, "", &changed)
	for _, k := range changed {
		if len(params) >= 24 {
			break
		}
		f := findField(schema, k)
		if sensitiveConfigKey(f, k) {
			continue
		}
		ov, ook := old.Lookup(k)
		nv, nok := next.Lookup(k)
		params["old:"+k] = settingPreview(f, ov, ook)
		params["new:"+k] = settingPreview(f, nv, nok)
	}
	res := &v1.SaveGameServerSettingsResponse{Revision: rev, ChangedKeys: changed}
	if len(changed) == 0 {
		return res, nil
	}
	if err := writeConfigRaw(s.InstallDir, path, out); err != nil {
		return nil, ErrSystem(err)
	}
	res.Revision = configRevision(out)
	h.forgetLayout(s.ID)
	// 接入信息（MGP 监听与密钥）以配置为准：立即按新配置刷新
	h.syncFromConfig(ctx, s)
	sort.Strings(changed)
	keys := changed
	if len(keys) > 40 {
		keys = keys[:40]
	}
	params["keys"] = strings.Join(keys, ",")
	params["count"] = itoa(len(changed))
	action := "settings"
	if rawMode {
		action = "settingsRaw"
	}
	running := h.processState(s, "main") == GameStateRunning
	if running && req.Restart {
		h.restartAsync(ctx, s, "main")
		res.Restarted = true
	} else if running {
		res.PendingRestart = true
	}
	params["restarted"] = boolStr(res.Restarted)
	h.history(ctx, s.ID, "config", action, params, "success", "")
	return res, nil
}

// ---- 文件（服务端目录；与应用实例的文件接口同构）----

func (h *GameHostingUsecase) store(ctx context.Context, id string) (file.Store, string, string, error) {
	s, err := h.servers.Get(ctx, id)
	if err != nil {
		return nil, "", "", err
	}
	if s.Mode != entgameserver.ModeHosted || s.InstallDir == "" {
		return nil, "", "", ErrGameNotHosted
	}
	store, err := file.NewLocalStore(s.InstallDir)
	if err != nil {
		return nil, "", "", ErrSystem(err)
	}
	uid, _ := h.actor(ctx)
	return store, s.InstallDir, uid, nil
}

func (h *GameHostingUsecase) FileList(ctx context.Context, req *v1.GetInstanceFileListRequest) (*v1.GetInstanceFileListResponse, error) {
	store, _, _, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 10
	}
	if req.PageSize > 100 {
		req.PageSize = 100
	}
	var result []*v1.FileEntryInfo
	if req.Keywords != nil {
		result, err = store.Search(ctx, req.Path, req.GetKeywords(), req.GetIncludeSubDir())
	} else {
		result, err = store.List(ctx, req.Path, req.SortField, req.IsDesc)
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	total := int64(len(result))
	start, end := (req.Page-1)*req.PageSize, req.Page*req.PageSize
	var pages []*v1.FileEntryInfo
	if start >= 0 && start < total {
		pages = result[start:min(end, total)]
	}
	file.FillChildCounts(ctx, store, pages)
	directory, err := store.DirInfo(ctx, req.Path)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.GetInstanceFileListResponse{Directory: directory, Items: pages, Page: req.Page, PageSize: req.PageSize, Total: total}, nil
}

func (h *GameHostingUsecase) FileTree(ctx context.Context, req *v1.GetInstanceFileTreeRequest) (*v1.GetInstanceFileTreeResponse, error) {
	store, _, _, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	entries, err := store.List(ctx, req.Path, v1.FileSortField_FILE_SORT_FIELD_NAME, false)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.GetInstanceFileTreeResponse{Path: req.Path, Nodes: toTreeNodes(entries)}, nil
}

func (h *GameHostingUsecase) CreateFile(ctx context.Context, req *v1.CreateInstanceFileRequest) (*v1.CreateInstanceFileResponse, error) {
	store, _, _, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if req.Info == nil {
		return nil, ErrGameServerInvalid
	}
	if err := store.Create(ctx, req.Info); err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.CreateInstanceFileResponse{}, nil
}

func (h *GameHostingUsecase) RenameFile(ctx context.Context, req *v1.RenameInstanceFileRequest) (*v1.RenameInstanceFileResponse, error) {
	store, _, _, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	path, err := store.Rename(ctx, req.Path, req.NewName)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.RenameInstanceFileResponse{Path: path}, nil
}

func (h *GameHostingUsecase) CopyFile(ctx context.Context, req *v1.CopyInstanceFileRequest) (*v1.CopyInstanceFileResponse, error) {
	store, base, uid, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	copier, ok := store.(file.Copier)
	if !ok {
		return nil, ErrFileSourceUnsupported
	}
	t := file.NewCopyTask(task.Meta{UserID: uid, Title: transferTitle("复制", req.Paths)}, copier, file.TransferPayload{BasePath: base, Paths: req.Paths, Target: req.TargetPath})
	info, err := submitTransfer(ctx, h.tasks, t)
	if err != nil {
		return nil, err
	}
	return &v1.CopyInstanceFileResponse{Task: info}, nil
}

func (h *GameHostingUsecase) CutFile(ctx context.Context, req *v1.CutInstanceFileRequest) (*v1.CutInstanceFileResponse, error) {
	store, base, uid, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	mover, ok := store.(file.Mover)
	if !ok {
		return nil, ErrFileSourceUnsupported
	}
	t := file.NewMoveTask(task.Meta{UserID: uid, Title: transferTitle("移动", req.Paths)}, mover, file.TransferPayload{BasePath: base, Paths: req.Paths, Target: req.TargetPath})
	info, err := submitTransfer(ctx, h.tasks, t)
	if err != nil {
		return nil, err
	}
	return &v1.CutInstanceFileResponse{Task: info}, nil
}

func (h *GameHostingUsecase) DeleteFiles(ctx context.Context, req *v1.BatchDeleteInstanceFileRequest) (*v1.BatchDeleteInstanceFileResponse, error) {
	store, _, _, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.BatchDeleteInstanceFileResponse{Items: store.Delete(ctx, req.Paths)}, nil
}

func (h *GameHostingUsecase) CompressFiles(ctx context.Context, req *v1.BatchCompressInstanceFileRequest) (*v1.BatchCompressInstanceFileResponse, error) {
	store, _, _, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	archiver, ok := store.(file.Archiver)
	if !ok {
		return nil, ErrFileSourceUnsupported
	}
	output, err := archiver.Compress(ctx, req.Paths, req.GetTargetPath())
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.BatchCompressInstanceFileResponse{OutputPath: output}, nil
}

func (h *GameHostingUsecase) UnzipFile(ctx context.Context, req *v1.UnzipInstanceFileRequest) (*v1.UnzipInstanceFileResponse, error) {
	store, _, _, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	archiver, ok := store.(file.Archiver)
	if !ok {
		return nil, ErrFileSourceUnsupported
	}
	output, err := archiver.Unzip(ctx, req.Path, req.GetTargetPath())
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.UnzipInstanceFileResponse{OutputPath: output}, nil
}

func (h *GameHostingUsecase) EditFile(ctx context.Context, req *v1.EditInstanceFileRequest) (*v1.EditInstanceFileResponse, error) {
	store, _, _, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if len(req.Content) > file.MaxLoadFileSize {
		return nil, ErrSystem(fmt.Errorf("文件太大"))
	}
	if err := store.Write(ctx, req.Path, bytes.NewReader(req.Content)); err != nil {
		return nil, ErrSystem(err)
	}
	h.forgetLayout(req.Id)
	return &v1.EditInstanceFileResponse{}, nil
}

// CreateFileDownload 服务端目录里一个文件的下载凭证。
func (h *GameHostingUsecase) CreateFileDownload(ctx context.Context, req *v1.InstanceFileDownloadRequest) (*v1.FileDownload, error) {
	_, base, uid, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	realPath, err := file.ResolveLocalPath(base, req.Path)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if st, err := os.Stat(realPath); err != nil || st.IsDir() {
		return nil, ErrFileNotExist
	}
	return h.instances.downloads.Issue(uid, Download{Path: realPath})
}

// CreateFileUpload 开始或续传服务端目录里的一次上传。
func (h *GameHostingUsecase) CreateFileUpload(ctx context.Context, req *v1.InstanceFileUploadRequest) (*v1.UploadInfo, error) {
	if req.FileSize > math.MaxInt64 {
		return nil, ErrUploadRequestInvalid
	}
	store, base, uid, err := h.store(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if uid == "" {
		return nil, ErrTokenInvalid
	}
	// 上传目录可能还不存在（例如更新页的 .momoko/uploads）：在服务端目录内安全地创建
	realPath, err := file.EnsureLocalDir(base, req.Path)
	if err != nil {
		return nil, ErrSystem(err)
	}
	seed := file.NewChunkedUpload(req.Hash, realPath, req.FileName, req.FileSize, true)
	row, err := h.instances.fileRepo.GetOrCreate(ctx, uid, seed)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if row.Completed {
		return toUploadInfo(row, &file.Upload{}), nil
	}
	u, err := buildUpload(h.instances.fileRepo, uid, row)
	if err != nil {
		return nil, err
	}
	if err := store.PrepareUpload(ctx, u); err != nil {
		return nil, ErrSystem(err)
	}
	uploadCache.Set(row.ID, &file.ChunkedUpload{FileUpload: row})
	return toUploadInfo(row, u), nil
}

// ---- 日志 ----

// ListLogs 服务端日志文件（<log.directory>/<模块>.log）。
func (h *GameHostingUsecase) ListLogs(ctx context.Context, id string) (*v1.ListGameServerLogsResponse, error) {
	s, ha, l, _, err := h.hosted(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &v1.ListGameServerLogsResponse{FileDisabled: !l.LogFile}
	if rel, ok := relInside(s.InstallDir, l.LogDir); ok {
		out.Dir = rel
	} else {
		out.Dir = l.LogDir
	}
	for _, m := range ha.Spec().LogModules {
		lm := &v1.GameServerLogModule{Key: m, File: m + ".log"}
		if st, err := os.Stat(filepath.Join(l.LogDir, m+".log")); err == nil {
			lm.Exists, lm.Size, lm.ModifiedAt = true, st.Size(), timestamppb.New(st.ModTime())
		}
		out.Modules = append(out.Modules, lm)
	}
	return out, nil
}

var logLevelRank = map[string]int{"debug": 0, "info": 1, "warn": 2, "error": 3}

func logLevelOf(level string) string {
	l := strings.ToLower(level)
	for _, k := range []string{"debug", "info", "warn", "error"} {
		if strings.HasPrefix(l, k) {
			return k
		}
	}
	return l
}

// TailLog 读取一个日志模块的最近记录（JSONL，从末尾向前，按级别与关键字筛选）。
func (h *GameHostingUsecase) TailLog(ctx context.Context, req *v1.TailGameServerLogRequest) (*v1.TailGameServerLogResponse, error) {
	_, ha, l, _, err := h.hosted(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	found := false
	for _, m := range ha.Spec().LogModules {
		if m == req.Module {
			found = true
		}
	}
	if !found {
		return nil, ErrGameServerInvalid
	}
	limit := int(req.Limit)
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	minRank, filterLevel := logLevelRank[strings.ToLower(req.Level)], req.Level != ""
	q := strings.ToLower(strings.TrimSpace(req.Q))
	match := func(line []byte) bool {
		if q != "" && !bytes.Contains(bytes.ToLower(line), []byte(q)) {
			return false
		}
		if filterLevel {
			var head struct {
				Level string `json:"level"`
			}
			if json.Unmarshal(line, &head) != nil {
				return false
			}
			if r, ok := logLevelRank[logLevelOf(head.Level)]; !ok || r < minRank {
				return false
			}
		}
		return true
	}
	path := filepath.Join(l.LogDir, req.Module+".log")
	res, err := logtail.Tail(path, req.Before, limit, match)
	if errors.Is(err, os.ErrNotExist) {
		return &v1.TailGameServerLogResponse{}, nil
	}
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.TailGameServerLogResponse{NextBefore: res.Next, Size: res.Size}
	for _, line := range res.Lines {
		e := &v1.GameServerLogEntry{}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			e.Raw = line
			out.Items = append(out.Items, e)
			continue
		}
		if t, ok := m["time"].(string); ok {
			if pt, err := time.Parse(time.RFC3339Nano, t); err == nil {
				e.Time = timestamppb.New(pt)
			}
		}
		if lv, ok := m["level"].(string); ok {
			e.Level = logLevelOf(lv)
		}
		if msg, ok := m["msg"].(string); ok {
			e.Message = msg
		}
		for _, k := range []string{"time", "level", "msg", "module"} {
			delete(m, k)
		}
		if len(m) > 0 {
			if st, err := structpb.NewStruct(m); err == nil {
				e.Attrs = st
			}
		}
		out.Items = append(out.Items, e)
	}
	return out, nil
}

// 学マス 服务端（gakumas/server）的托管驱动。以下约定全部来自服务端源码：
//   - cmd/gakumas：`gakumas-server -config <file>` 启动，`gakumas-server mgp keygen` 生成密钥；收到 Ctrl+C / SIGTERM 时保存全部玩家后退出；
//   - config/config.go：配置结构、默认值与取值范围（解析时拒绝未知字段，相对路径相对配置文件所在目录）；
//   - app.Version：构建时用 -ldflags "-X gucooing/gakumas/server/app.Version=..." 注入的版本；
//   - pkg/log：日志按模块写 <log.directory>/<app|game|gateway|sdk|packet>.log（JSONL）；
//   - tools/resource-server：`resource-server serve -listen -origin -root`，GET /health，显式任务 verify / update，
//     数据目录默认是「含 server/go.mod 的项目根」下的 resource（manifest.json、active.json、progress.json）。

const (
	gakumasModule      = "gucooing/gakumas/server"
	gakumasMainPath    = "gucooing/gakumas/server/cmd/gakumas"
	gakumasVersionVar  = "gucooing/gakumas/server/app.Version"
	gakumasResourceMod = "gucooing/gakumas/server/tools/resource-server"
	gakumasConfigFile  = "config.json"
	gakumasTemplate    = "config.example.json"
)

// 配置里各监听的默认值（config.Default）。
var gakumasDefaultListens = map[string]string{
	"grpc": "127.0.0.1:50051",
	"http": "127.0.0.1:8080",
	"mgp":  "127.0.0.1:8081",
}

const gakumasDefaultResourceListen = "127.0.0.1:8090"

var gakumasLogModules = []string{"app", "game", "gateway", "sdk", "packet"}

func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

type gakumasHosting struct {
	h *GameHostingUsecase
}

func (g *gakumasHosting) Capabilities() []string {
	return []string{"console", "files", "logs", "settings", "update", "resource", "backup"}
}

func (g *gakumasHosting) Spec() GameHostingSpec {
	return GameHostingSpec{
		Roles: []*v1.GameAdapterRole{
			{Key: "main", Executable: "gakumas-server", Listens: []string{"grpc", "http", "mgp"}},
			{Key: "resource", Executable: "resource-server", Optional: true, Listens: []string{"resource"}},
		},
		ConfigFile:  gakumasConfigFile,
		LogModules:  gakumasLogModules,
		BackupScope: []string{gakumasConfigFile, "data/", "database"},
	}
}

func (g *gakumasHosting) State(ctx context.Context, s *gen.GameServer) string {
	return g.h.processState(s, "main")
}

func (g *gakumasHosting) Describe(ctx context.Context, s *gen.GameServer, info *v1.GameServerInfo) {
	g.h.describe(ctx, s, info)
}

func (g *gakumasHosting) configKeys() gameHostConfigKeys {
	return gameHostConfigKeys{
		MGPKeyID:        "mgp.key_id",
		MGPSecret:       "mgp.secret",
		MomokoURL:       "momoko.url",
		MomokoAppID:     "momoko.app_id",
		MomokoAppSecret: "momoko.app_secret",
		Pay: &gameHostPayKeys{
			MerchantPrivateKey: "pay.merchant_private_key",
			PlatformPublicKey:  "pay.platform_public_key",
		},
	}
}

func docString(doc *jsondoc.Object, path, def string) string {
	v, ok := doc.Lookup(path)
	if !ok {
		return def
	}
	if s, ok := v.(string); ok {
		return s
	}
	return def
}

func docInt(doc *jsondoc.Object, path string, def int) int {
	v, ok := doc.Lookup(path)
	if !ok {
		return def
	}
	if n, ok := v.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	}
	return def
}

func docBool(doc *jsondoc.Object, path string, def bool) bool {
	v, ok := doc.Lookup(path)
	if !ok {
		return def
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return def
}

// loadLayout 解析服务端目录与配置。
func (g *gakumasHosting) loadLayout(dir, configFile string) (*gameHostLayout, error) {
	if configFile == "" {
		configFile = gakumasConfigFile
	}
	l := &gameHostLayout{Dir: dir, ConfigFile: configFile, ConfigPath: filepath.Join(dir, configFile)}
	raw, err := os.ReadFile(l.ConfigPath)
	if err != nil {
		return nil, err
	}
	doc, err := jsondoc.Parse(raw)
	if err != nil {
		return nil, err
	}
	g.fillLayout(l, doc)
	return l, nil
}

func (g *gakumasHosting) fillLayout(l *gameHostLayout, doc *jsondoc.Object) {
	l.Doc = doc
	l.Listens = map[string]string{
		"grpc": docString(doc, "grpc_listen", gakumasDefaultListens["grpc"]),
		"http": docString(doc, "http_listen", gakumasDefaultListens["http"]),
		"mgp":  docString(doc, "mgp.listen", gakumasDefaultListens["mgp"]),
	}
	l.MGPKeyID = docString(doc, "mgp.key_id", "")
	l.MGPSecret = docString(doc, "mgp.secret", "")
	l.DataDir = l.relPath(docString(doc, "data_path", "data"))
	l.ResDir = l.relPath(docString(doc, "resource_path", "res"))
	l.LogDir = l.relPath(docString(doc, "log.directory", "log"))
	l.LogFile = docBool(doc, "log.file", true)
	l.DBDriver = docString(doc, "database.driver", "sqlite")
	if l.DBDriver == "sqlite" {
		l.DBPath = l.relPath(docString(doc, "database.path", "./gakumas.sqlite"))
	}
	l.Probes = []gameHostProbe{
		{Key: "grpc", Network: "tcp", Listen: l.Listens["grpc"]},
		{Key: "http", Network: "tcp", Listen: l.Listens["http"]},
	}
	l.BackupDirs = []string{l.DataDir}
	// 停服时保存全部玩家，单次落库期限是 game.save_timeout_seconds
	l.StopTimeout = docInt(doc, "game.save_timeout_seconds", 15) + 15
	l.Executable = filepath.Join(l.Dir, exeName("gakumas-server"))
	l.ResExe = filepath.Join(l.Dir, exeName("resource-server"))
	l.ResOrigin = docString(doc, "resource_server_url", "")
}

// resourceRoot 资源服务器的默认数据目录：从服务端目录向上找到含 server/go.mod 的项目根，取其中的 resource。
func gakumasResourceRoot(dir string) string {
	for cur := dir; ; cur = filepath.Dir(cur) {
		if _, err := os.Stat(filepath.Join(cur, "server", "go.mod")); err == nil {
			return filepath.Join(cur, "resource")
		}
		if filepath.Dir(cur) == cur {
			return ""
		}
	}
}

// checkBuild 读取一个服务端可执行文件的构建信息并确认它是学マス 服务端。
func (g *gakumasHosting) checkBuild(path string) *v1.GameServerBuildInfo {
	return checkGoBuild(path, gakumasModule, gakumasMainPath, gakumasVersionVar)
}

// resolveBuildPath 候选构建：目录时取其中的服务端可执行文件；相对路径相对服务端目录。
func (g *gakumasHosting) resolveBuildPath(dir, path string) string {
	return resolveExecutablePath(dir, path, "gakumas-server")
}

func countFiles(dir, ext string) (int, error) {
	n := 0
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && (ext == "" || strings.EqualFold(filepath.Ext(d.Name()), ext)) {
			n++
		}
		return nil
	})
	return n, err
}

func validListen(addr string) bool {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return false
	}
	_ = host
	p, err := strconv.Atoi(port)
	return err == nil && p > 0 && p < 65536
}

func validOrigin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

func hostCheck(key, state string, params map[string]string, err error) *v1.GameServerCheck {
	c := &v1.GameServerCheck{Key: key, State: state, Params: params}
	if err != nil {
		c.ErrorMessage = err.Error()
	}
	return c
}

// detect 识别服务端目录：可执行文件、配置、数据库、资源表、数据、密钥、资源服务器与镜像、端口占用。
func (g *gakumasHosting) detect(ctx context.Context, dir, configFile string, listens map[string]string, selfID string) (*v1.DetectGameServerDirResponse, error) {
	out := &v1.DetectGameServerDirResponse{Listens: map[string]string{}}
	dir = strings.TrimSpace(dir)
	if dir == "" || !filepath.IsAbs(dir) {
		out.Checks = append(out.Checks, hostCheck("dir", "fail", map[string]string{"dir": dir}, errors.New("absolute path required")))
		return out, nil
	}
	dir = filepath.Clean(dir)
	out.InstallDir = dir
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		out.Checks = append(out.Checks, hostCheck("dir", "fail", map[string]string{"dir": dir}, err))
		return out, nil
	}
	// 可执行文件与版本
	out.Build = g.checkBuild(filepath.Join(dir, exeName("gakumas-server")))
	out.Checks = append(out.Checks, executableCheck(out.Build))
	// 配置：优先指定的，其次 config.json，没有时从 config.example.json 复制
	l, doc, ok := detectConfig(out, dir, configFile, gakumasConfigFile, gakumasTemplate)
	if !ok {
		return out, nil
	}
	g.fillLayout(l, doc)
	// 数据库
	switch l.DBDriver {
	case "sqlite":
		params := map[string]string{"driver": "sqlite", "path": l.DBPath}
		if st, err := os.Stat(l.DBPath); err == nil {
			params["size"] = strconv.FormatInt(st.Size(), 10)
			out.Checks = append(out.Checks, hostCheck("database", "ok", params, nil))
		} else {
			out.Checks = append(out.Checks, hostCheck("database", "warn", params, nil))
		}
	default:
		params := map[string]string{"driver": l.DBDriver}
		if u, err := url.Parse(docString(doc, "database.dsn", "")); err == nil && u.Host != "" {
			params["host"] = u.Host
		}
		out.Checks = append(out.Checks, hostCheck("database", "ok", params, nil))
	}
	// 资源表与手写数据
	if n, err := countFiles(l.ResDir, ".json"); err == nil && n > 0 {
		out.Checks = append(out.Checks, hostCheck("resources", "ok", map[string]string{"path": l.ResDir, "files": strconv.Itoa(n)}, nil))
	} else {
		out.Checks = append(out.Checks, hostCheck("resources", "fail", map[string]string{"path": l.ResDir}, err))
	}
	if n, err := countFiles(l.DataDir, ".json"); err == nil && n > 0 {
		out.Checks = append(out.Checks, hostCheck("data", "ok", map[string]string{"path": l.DataDir, "files": strconv.Itoa(n)}, nil))
	} else {
		out.Checks = append(out.Checks, hostCheck("data", "fail", map[string]string{"path": l.DataDir}, err))
	}
	// MGP 密钥
	out.MgpKeyPresent = l.MGPKeyID != "" && l.MGPSecret != ""
	out.MgpKeyId = l.MGPKeyID
	if out.MgpKeyPresent {
		out.Checks = append(out.Checks, hostCheck("mgpKey", "ok", map[string]string{"keyId": l.MGPKeyID}, nil))
	} else {
		out.Checks = append(out.Checks, hostCheck("mgpKey", "pending", nil, nil))
	}
	// 配置里的 token_secret 仍是示例里的公开值
	if out.ConfigExists {
		if tpl, err := os.ReadFile(filepath.Join(dir, gakumasTemplate)); err == nil {
			if tdoc, err := jsondoc.Parse(tpl); err == nil {
				if a := docString(doc, "game.token_secret", ""); a != "" && a == docString(tdoc, "game.token_secret", "") {
					out.Checks = append(out.Checks, hostCheck("tokenSecret", "warn", map[string]string{"template": gakumasTemplate}, nil))
				}
			}
		}
	} else {
		out.Checks = append(out.Checks, hostCheck("tokenSecret", "warn", map[string]string{"template": gakumasTemplate}, nil))
	}
	// 监听地址（请求里给出的优先）
	for _, k := range []string{"grpc", "http", "mgp"} {
		out.Listens[k] = l.Listens[k]
		if v := strings.TrimSpace(listens[k]); v != "" {
			out.Listens[k] = v
		}
	}
	// 资源服务器与镜像
	if st, err := os.Stat(l.ResExe); err == nil && !st.IsDir() {
		out.HasResourceServer = true
	}
	out.ResourceOrigin = l.ResOrigin
	out.ResourceRoot = gakumasResourceRoot(dir)
	resListen := gakumasDefaultResourceListen
	if u, err := url.Parse(l.ResOrigin); err == nil && u.Port() != "" {
		resListen = net.JoinHostPort("127.0.0.1", u.Port())
	}
	if v := strings.TrimSpace(listens["resource"]); v != "" {
		resListen = v
	}
	if out.HasResourceServer {
		out.Listens["resource"] = resListen
		out.Checks = append(out.Checks, hostCheck("resourceServer", "ok", map[string]string{"file": filepath.Base(l.ResExe)}, nil))
		if out.ResourceRoot != "" {
			if m, err := readResourceManifest(out.ResourceRoot); err == nil {
				out.Checks = append(out.Checks, hostCheck("mirror", "ok", map[string]string{
					"root": out.ResourceRoot, "version": strconv.Itoa(m.Version), "revision": strconv.Itoa(m.Revision),
					"objects": strconv.Itoa(m.Objects), "bytes": strconv.FormatInt(m.Bytes, 10), "published": strconv.FormatBool(m.Published),
				}, nil))
			} else {
				out.Checks = append(out.Checks, hostCheck("mirror", "warn", map[string]string{"root": out.ResourceRoot}, err))
			}
		} else {
			out.Checks = append(out.Checks, hostCheck("mirror", "warn", nil, nil))
		}
	}
	// 端口占用（同一台服务器自己的进程在运行时不算）
	selfRunning := selfID != "" && g.h.serverRunning(ctx, selfID)
	for _, k := range []string{"grpc", "http", "mgp", "resource"} {
		addr, ok := out.Listens[k]
		if !ok {
			continue
		}
		params := map[string]string{"role": k, "listen": addr}
		switch {
		case !validListen(addr):
			out.Checks = append(out.Checks, hostCheck("port", "fail", params, errors.New("invalid listen address")))
		case selfRunning:
			out.Checks = append(out.Checks, hostCheck("port", "pending", params, nil))
		default:
			if err := netprobe.Free(addr); err != nil {
				out.Checks = append(out.Checks, hostCheck("port", "warn", params, err))
			} else {
				out.Checks = append(out.Checks, hostCheck("port", "ok", params, nil))
			}
		}
	}
	out.Ok = checksOK(out.Checks)
	return out, nil
}

// configure 写服务端配置：不存在时从模板复制，写入监听地址与 MGP 密钥（其余字段原样保留）。
func (g *gakumasHosting) configure(dir string, spec *v1.GameServerHostedSpec, keyID, secret string) (*gameHostLayout, error) {
	configFile := spec.ConfigFile
	if configFile == "" {
		configFile = gakumasConfigFile
	}
	path := filepath.Join(dir, configFile)
	doc, err := readConfigOrTemplate(dir, path, firstNonEmpty(spec.ConfigTemplate, gakumasTemplate))
	if err != nil {
		return nil, err
	}
	keys := map[string]string{"grpc": "grpc_listen", "http": "http_listen", "mgp": "mgp.listen"}
	for role, key := range keys {
		v := strings.TrimSpace(spec.Listens[role])
		if v == "" {
			continue
		}
		if !validListen(v) {
			return nil, fmt.Errorf("invalid listen address %q", v)
		}
		if err := doc.Assign(key, v); err != nil {
			return nil, err
		}
	}
	if spec.ResourceServer && strings.TrimSpace(spec.ResourceOrigin) != "" {
		origin := strings.TrimRight(strings.TrimSpace(spec.ResourceOrigin), "/")
		if !validOrigin(origin) {
			return nil, fmt.Errorf("invalid resource origin %q", origin)
		}
		if err := doc.Assign("resource_server_url", origin); err != nil {
			return nil, err
		}
	}
	if keyID != "" {
		if err := doc.Assign("mgp.key_id", keyID); err != nil {
			return nil, err
		}
		if err := doc.Assign("mgp.secret", secret); err != nil {
			return nil, err
		}
	}
	if err := writeConfigDoc(dir, path, doc); err != nil {
		return nil, err
	}
	l := &gameHostLayout{Dir: dir, ConfigFile: configFile, ConfigPath: path}
	g.fillLayout(l, doc)
	return l, nil
}

// writeConfigDoc 写回配置：原文件先复制到 .momoko/config-history/，再原子替换。
func writeConfigDoc(dir, path string, doc *jsondoc.Object) error {
	out, err := jsondoc.Marshal(doc)
	if err != nil {
		return err
	}
	return writeConfigRaw(dir, path, out)
}

func writeConfigRaw(dir, path string, out []byte) error {
	if old, err := os.ReadFile(path); err == nil {
		hist := filepath.Join(dir, gameHostingDir, "config-history")
		if err := os.MkdirAll(hist, 0o755); err == nil {
			name := filepath.Base(path) + "." + time.Now().Format("20060102-150405") + ".bak"
			_ = os.WriteFile(filepath.Join(hist, name), old, 0o600)
			pruneOldFiles(hist, filepath.Base(path)+".", 20)
		}
	}
	tmp := path + ".momoko-tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// pruneOldFiles 只保留目录里以 prefix 开头的最新 keep 个文件。
func pruneOldFiles(dir, prefix string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			names = append(names, e.Name())
		}
	}
	if len(names) <= keep {
		return
	}
	// 文件名带时间戳，字典序即时间序
	sortHostNames(names)
	for _, n := range names[:len(names)-keep] {
		_ = os.Remove(filepath.Join(dir, n))
	}
}

func sortHostNames(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func quoteArg(s string) string {
	if strings.ContainsAny(s, " \t\"") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

// ctrlC 写入 PTY 的 Ctrl+C：Unix 伪终端转为 SIGINT，Windows ConPTY 转为 CTRL_C_EVENT；
// 服务端（signal.NotifyContext(os.Interrupt, SIGTERM)）据此保存全部玩家后退出。
const ctrlC = "\x03"

// processes 托管的进程：游戏服务端，以及可选的资源服务器。
func (g *gakumasHosting) processes(l *gameHostLayout, opts *gameHostingOptions) []gameHostProcess {
	out := []gameHostProcess{{
		Role:        "main",
		Command:     exeName("gakumas-server") + " -config " + quoteArg(l.ConfigFile),
		StopCommand: ctrlC,
		StopTimeout: l.StopTimeout,
		Listens:     map[string]string{"grpc": l.Listens["grpc"], "http": l.Listens["http"], "mgp": l.Listens["mgp"]},
	}}
	if opts.ResourceServer {
		cmd := exeName("resource-server") + " serve -listen " + quoteArg(opts.ResourceListen)
		if l.ResOrigin != "" {
			cmd += " -origin " + quoteArg(strings.TrimRight(l.ResOrigin, "/"))
		}
		if opts.ResourceRoot != "" {
			cmd += " -root " + quoteArg(opts.ResourceRoot)
		}
		out = append(out, gameHostProcess{
			Role:        "resource",
			Command:     cmd,
			StopCommand: ctrlC,
			StopTimeout: 10,
			Listens:     map[string]string{"resource": opts.ResourceListen},
		})
	}
	return out
}

// ---- 专用设置表单（config.Config 的结构与 Validate 的取值范围）----

func gsField(key, typ string, opts ...func(*v1.GameSettingsField)) *v1.GameSettingsField {
	f := &v1.GameSettingsField{Key: key, Type: typ, RequiresRestart: true}
	for _, o := range opts {
		o(f)
	}
	return f
}

func gsRange(min, max int64) func(*v1.GameSettingsField) {
	return func(f *v1.GameSettingsField) {
		f.HasMin, f.Min = true, min
		if max > 0 {
			f.HasMax, f.Max = true, max
		}
	}
}

func gsOptions(o ...string) func(*v1.GameSettingsField) {
	return func(f *v1.GameSettingsField) { f.Options = o }
}

func gsRequired(f *v1.GameSettingsField) { f.Required = true }

// settingsSchema 配置字段的提示（标签分组、类型、选项与取值范围）：专用设置展示的是整个配置文件，
// 这里只给认识的字段补充类型与校验；不在这里的字段照样显示、照样能改。服务端只在启动时读取配置，全部修改都要重启生效。
func (g *gakumasHosting) settingsSchema() []*v1.GameSettingsSection {
	return []*v1.GameSettingsSection{
		{Key: "net", Fields: []*v1.GameSettingsField{
			gsField("grpc_listen", "listen", gsRequired),
			gsField("http_listen", "listen", gsRequired),
			gsField("http_url", "url", gsRequired),
			gsField("resource_server_url", "url"),
			gsField("tls_cert", "path"),
			gsField("tls_key", "path"),
		}},
		{Key: "database", Fields: []*v1.GameSettingsField{
			gsField("database.driver", "enum", gsOptions("sqlite", "postgres")),
			gsField("database.path", "path"),
			gsField("database.dsn", "secret"),
			gsField("database.max_open_connections", "int", gsRange(2, 1024)),
			gsField("database.max_idle_connections", "int", gsRange(1, 1024)),
			gsField("database.busy_timeout_seconds", "int", gsRange(1, 3600)),
		}},
		{Key: "paths", Fields: []*v1.GameSettingsField{
			gsField("resource_path", "path", gsRequired),
			gsField("data_path", "path", gsRequired),
		}},
		{Key: "account", Fields: []*v1.GameSettingsField{
			gsField("auto_register", "bool"),
			gsField("session_hours", "int", gsRange(1, 8760)),
			gsField("packet_secret", "secret", gsRequired),
		}},
		{Key: "game", Fields: []*v1.GameSettingsField{
			gsField("game.save_interval_seconds", "int", gsRange(1, 86400)),
			gsField("game.disconnect_retention_seconds", "int", gsRange(1, 86400)),
			gsField("game.session_retention_hours", "int", gsRange(1, 8760)),
			gsField("game.save_workers", "int", gsRange(1, 128)),
			gsField("game.save_queue_per_worker", "int", gsRange(1, 4096)),
			gsField("game.save_timeout_seconds", "int", gsRange(1, 3600)),
			gsField("game.response_cache_entries", "int", gsRange(1, 4096)),
			gsField("game.response_cache_seconds", "int", gsRange(1, 86400)),
			gsField("game.backup_keep", "int", gsRange(1, 100)),
			gsField("game.login_log_days", "int", gsRange(1, 3650)),
			gsField("game.gm_request_days", "int", gsRange(1, 3650)),
			gsField("game.token_secret", "secret", gsRequired),
		}},
		{Key: "log", Fields: []*v1.GameSettingsField{
			gsField("log.level", "enum", gsOptions("debug", "info", "warn", "error")),
			gsField("log.directory", "path"),
			gsField("log.console", "bool"),
			gsField("log.file", "bool"),
			gsField("log.max_size_mb", "int", gsRange(1, 0)),
			gsField("log.max_backups", "int", gsRange(1, 0)),
			gsField("log.packet_bodies", "bool"),
			gsField("log.packet_hex", "bool"),
			gsField("log.packet_blacklist", "list"),
		}},
		{Key: "pay", Fields: []*v1.GameSettingsField{
			gsField("pay.merchant_private_key", "secret"),
			gsField("pay.platform_public_key", "string"),
		}},
		{Key: "mgp", Fields: []*v1.GameSettingsField{
			gsField("mgp.listen", "listen", gsRequired),
			gsField("mgp.key_id", "string"),
			gsField("mgp.secret", "secret"),
		}},
	}
}

// 托管任务的类型（任务管理器 type，前缀 game.server.）。
const (
	gameTaskResourceVerify = gameTaskResource + ".verify"
	gameTaskResourceUpdate = gameTaskResource + ".update"
)

// 任务步骤：key 给本页面本地化，标题给「任务与日志」面板。
var gameTaskSteps = []struct{ key, title string }{
	{"check", "检查新构建"},
	{"stop", "停止服务端"},
	{"backup", "备份"},
	{"replace", "替换可执行文件"},
	{"start", "启动服务端"},
	{"health", "健康检查"},
	{"rollback", "回滚"},
	{"snapshot", "数据库快照"},
	{"archive", "打包"},
	{"extract", "解压"},
	{"run", "运行资源服务器任务"},
	{"restart", "重启资源服务器"},
}

func stepTitle(key string) string {
	for _, s := range gameTaskSteps {
		if s.key == key {
			return s.title
		}
	}
	return key
}

func stepKey(title string) string {
	for _, s := range gameTaskSteps {
		if s.title == title {
			return s.key
		}
	}
	return title
}

func stepTitles(keys ...string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = stepTitle(k)
	}
	return out
}

func gameHistoryResult(result string) enthistory.Result {
	switch result {
	case "failed":
		return enthistory.ResultFailed
	case "rolled_back":
		return enthistory.ResultRolledBack
	case "running":
		return enthistory.ResultRunning
	default:
		return enthistory.ResultSuccess
	}
}

func anyValue(v any) *structpb.Value {
	pv, err := structpb.NewValue(v)
	if err != nil {
		return nil
	}
	return pv
}

// hostTask 托管任务（一次性，不可续跑：重启后标记为中断）。
type hostTask struct {
	meta task.Meta
	run  func(ctx context.Context, r task.Reporter) error
}

func (t *hostTask) Meta() task.Meta                                { return t.meta }
func (t *hostTask) Run(ctx context.Context, r task.Reporter) error { return t.run(ctx, r) }
func (t *hostTask) Payload() any                                   { return nil }

// submitTask 提交一个托管任务；同一台服务器同一时间只有一个独占任务（资源任务单独计）。
func (h *GameHostingUsecase) submitTask(ctx context.Context, s *gen.GameServer, typ, title string, steps []string, resource bool, timeout time.Duration, fn func(ctx context.Context, r task.Reporter) error) (string, error) {
	id := uuid.NewString()
	release, ok := h.acquire(s.ID, id, resource)
	if !ok {
		return "", ErrGameHostingBusy
	}
	t := &hostTask{
		meta: task.Meta{
			ID:      id,
			Type:    typ,
			Kind:    task.KindOneShot,
			Title:   s.Name + " · " + title,
			Target:  s.ID,
			Source:  "game.server",
			Steps:   stepTitles(steps...),
			Timeout: timeout,
			Resume:  task.ResumeNone,
		},
		run: func(ctx context.Context, r task.Reporter) error {
			defer release()
			return fn(ctx, r)
		},
	}
	if _, err := h.tasks.Submit(ctx, t); err != nil {
		release()
		return "", ErrSystem(err)
	}
	return id, nil
}

// taskInfo 转为本页面的任务结构。
func (h *GameHostingUsecase) taskInfo(id string) *v1.GameServerTask {
	info, ok := h.tasks.Get(id)
	if !ok {
		return nil
	}
	out := &v1.GameServerTask{
		Id:         info.ID,
		Kind:       strings.TrimPrefix(info.Type, "game.server."),
		Status:     string(info.Status),
		Error:      info.Error,
		Total:      info.Total,
		Finished:   info.Finished,
		Message:    info.Message,
		CreateTime: timestamppb.New(info.CreateTime),
	}
	if info.StartTime != nil {
		out.StartTime = timestamppb.New(*info.StartTime)
	}
	if info.EndTime != nil {
		out.EndTime = timestamppb.New(*info.EndTime)
	}
	for _, st := range info.Steps {
		out.Steps = append(out.Steps, &v1.GameServerTaskStep{Key: stepKey(st.Title), State: string(st.State), Detail: st.Detail})
	}
	for _, lg := range info.Logs {
		out.Logs = append(out.Logs, &v1.GameServerTaskLog{Time: timestamppb.New(lg.Time), Level: string(lg.Level), Message: lg.Message})
	}
	if info.UserID != "" {
		if u, err := h.users.FindByID(context.Background(), info.UserID); err == nil {
			out.UserName = displayUserName(u)
		}
	}
	return out
}

// latestTask 某台服务器最近一次某类任务。
func (h *GameHostingUsecase) latestTask(ctx context.Context, serverID, typePrefix string) *v1.GameServerTask {
	infos, _, err := h.tasks.List(ctx, task.Filter{TypePrefix: typePrefix, Keywords: serverID}, 1, 1)
	if err != nil || len(infos) == 0 {
		return nil
	}
	return h.taskInfo(infos[0].ID)
}

// GetTask 查看托管任务。
func (h *GameHostingUsecase) GetTask(ctx context.Context, serverID, taskID string) (*v1.GameServerTask, error) {
	info, ok := h.tasks.Get(taskID)
	if !ok || info.Target != serverID || !strings.HasPrefix(info.Type, "game.server.") {
		return nil, response.BadRequest("任务不存在")
	}
	return h.taskInfo(taskID), nil
}

// CancelTask 取消托管任务。
func (h *GameHostingUsecase) CancelTask(ctx context.Context, serverID, taskID string) (*v1.GameServerTask, error) {
	if _, err := h.GetTask(ctx, serverID, taskID); err != nil {
		return nil, err
	}
	_, name := h.actor(ctx)
	h.tasks.Cancel(taskID, name)
	return h.taskInfo(taskID), nil
}

// ListHistory 变更记录。
func (h *GameHostingUsecase) ListHistory(ctx context.Context, req *v1.ListGameServerHistoryRequest) (*v1.ListGameServerHistoryResponse, error) {
	if _, err := h.servers.Get(ctx, req.Id); err != nil {
		return nil, err
	}
	page, size := int(req.Page), int(req.PageSize)
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	items, total, err := h.servers.repo.ListHistory(ctx, req.Id, req.Kind, (page-1)*size, size)
	if err != nil {
		return nil, ErrSystem(err)
	}
	out := &v1.ListGameServerHistoryResponse{Total: int32(total)}
	for _, it := range items {
		out.Items = append(out.Items, &v1.GameServerHistoryEntry{
			Id:           it.ID,
			Kind:         it.Kind,
			Action:       it.Action,
			Params:       it.Params,
			Result:       string(it.Result),
			Message:      it.Message,
			OperatorName: it.OperatorName,
			CreateTime:   timestamppb.New(it.CreateTime),
		})
	}
	return out, nil
}

// ---- 服务端程序更新 ----

const gameUploadDir = gameHostingDir + "/uploads"

// GetBuild 当前服务端程序、运行中的版本、已上传的构建与最近的更新任务。
func (h *GameHostingUsecase) GetBuild(ctx context.Context, id string) (*v1.GameServerBuild, error) {
	s, ha, l, _, err := h.hosted(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &v1.GameServerBuild{
		Current:   ha.checkBuild(l.Executable),
		UploadDir: gameUploadDir,
		Task:      h.latestTask(ctx, s.ID, gameTaskBuild),
	}
	if out.Current.Exists {
		if sum, err := gobuild.SHA256(l.Executable); err == nil {
			out.Current.Sha256 = sum
		}
	}
	if st := cachedStatusOf(s); st != nil && h.processState(s, "main") == GameStateRunning {
		out.RunningVersion = st.Version
		var detail gameStatusDetail
		if json.Unmarshal([]byte(s.Status), &detail) == nil {
			out.Migration = int32(detail.Database.Migration)
		}
	}
	if rec, err := h.servers.repo.LastHistory(ctx, s.ID, "server", "update", "success"); err == nil {
		out.LastUpdateTime = timestamppb.New(rec.CreateTime)
	}
	dir := filepath.Join(s.InstallDir, filepath.FromSlash(gameUploadDir))
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() || strings.HasSuffix(e.Name(), ".part") {
				continue
			}
			b := ha.checkBuild(filepath.Join(dir, e.Name()))
			b.Path = gameUploadDir + "/" + e.Name()
			out.Uploads = append(out.Uploads, b)
		}
	}
	return out, nil
}

// CheckBuild 检查候选构建。
func (h *GameHostingUsecase) CheckBuild(ctx context.Context, req *v1.CheckGameServerBuildRequest) (*v1.GameServerBuildInfo, error) {
	s, ha, _, _, err := h.hosted(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	path := ha.resolveBuildPath(s.InstallDir, req.Path)
	if path == "" {
		return nil, ErrGameServerInvalid
	}
	info := ha.checkBuild(path)
	info.Path = req.Path
	if info.Exists {
		if sum, err := gobuild.SHA256(path); err == nil {
			info.Sha256 = sum
		}
	}
	return info, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".momoko-tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// waitHealthy 等待服务端启动后 MGP status 可用（没有接入 MGP 时等驱动给出的第一个 TCP 监听可连）；进程退出即失败。
func (h *GameHostingUsecase) waitHealthy(ctx context.Context, s *gen.GameServer, l *gameHostLayout, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if h.processState(s, "main") != GameStateRunning {
			return "", errors.New("process_exited")
		}
		if MGPConfigured(s) {
			h.servers.forget(s.ID)
			st, err := h.servers.probe(ctx, s)
			if err == nil && st != nil {
				return st.Version, nil
			}
			last = err
		} else if addr := l.healthListen(); addr == "" {
			last = errors.New("no tcp listen to probe")
		} else if _, err := netprobe.TCP(ctx, addr, 2*time.Second); err == nil {
			return "", nil
		} else {
			last = err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if last == nil {
		last = errors.New("timeout")
	}
	return "", fmt.Errorf("health_timeout: %v", last)
}

// UpdateBuild 更新服务端程序：检查 → 停止 → 备份（数据库、配置与驱动给出的目录）→ 替换 → 启动 → 健康检查；
// 启动或健康检查失败时停止新版本、换回旧程序并从刚才的备份恢复数据，再按原状态启动。
func (h *GameHostingUsecase) UpdateBuild(ctx context.Context, req *v1.UpdateGameServerBuildRequest) (string, error) {
	s, ha, l, opts, err := h.hosted(ctx, req.Id)
	if err != nil {
		return "", err
	}
	candidate := ha.resolveBuildPath(s.InstallDir, req.Path)
	next := ha.checkBuild(candidate)
	if !next.Valid {
		return "", response.BadRequest("新构建无效：" + next.Error)
	}
	if abs, _ := filepath.Abs(candidate); strings.EqualFold(abs, l.Executable) {
		return "", response.BadRequest("新构建就是当前的服务端程序")
	}
	cur := ha.checkBuild(l.Executable)
	timeout := time.Duration(req.HealthTimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	hist := h.history(ctx, s.ID, "server", "update", map[string]string{"from": cur.Version, "to": next.Version, "source": req.Path}, "running", "")
	steps := []string{"check", "stop", "backup", "replace", "start", "health"}
	return h.submitTask(ctx, s, gameTaskBuild, "更新服务端", steps, false, 0, func(ctx context.Context, r task.Reporter) error {
		params := map[string]string{"from": cur.Version, "to": next.Version, "source": req.Path}
		fail := func(code string, err error) error {
			h.finishHistory(hist, "failed", code+": "+err.Error(), params)
			return err
		}
		r.Step(stepTitle("check"), "")
		check := ha.checkBuild(candidate)
		if !check.Valid {
			return fail("check", errors.New(check.Error))
		}
		sum, _ := gobuild.SHA256(candidate)
		r.Log(task.LogInfo, "new build "+filepath.Base(candidate)+" version="+check.Version+" sha256="+sum)
		wasRunning := h.processState(s, "main") == GameStateRunning
		r.Step(stepTitle("stop"), "")
		h.setPending(s.ID, "main", "stopping")
		err := h.stopRoles(ctx, s, "main", false)
		h.setPending(s.ID, "main", "")
		if err != nil {
			return fail("stop", err)
		}
		r.Step(stepTitle("backup"), "")
		b, err := h.runBackup(ctx, s, l, opts, "update", "", r)
		if err != nil {
			if wasRunning {
				_ = h.startRoles(ctx, s, "main")
			}
			return fail("backup", err)
		}
		params["backupId"] = b.ID
		r.Step(stepTitle("replace"), "")
		keep := filepath.Join(s.InstallDir, gameHostingDir, "builds", time.Now().Format("20060102-150405")+"-"+filepath.Base(l.Executable))
		if err := copyFile(l.Executable, keep); err != nil {
			return fail("replace", err)
		}
		pruneOldFiles(filepath.Dir(keep), "", 3)
		if err := copyFile(candidate, l.Executable); err != nil {
			_ = copyFile(keep, l.Executable)
			if wasRunning {
				_ = h.startRoles(ctx, s, "main")
			}
			return fail("replace", err)
		}
		r.Log(task.LogInfo, "previous build kept at "+keep)
		rollback := func(cause error) error {
			r.Step(stepTitle("rollback"), cause.Error())
			r.Log(task.LogError, "rolling back: "+cause.Error())
			_ = h.stopRoles(context.WithoutCancel(ctx), s, "main", true)
			if err := copyFile(keep, l.Executable); err != nil {
				r.Log(task.LogError, "restore previous build: "+err.Error())
			}
			if err := h.extractBackup(context.WithoutCancel(ctx), s, l, b); err != nil {
				r.Log(task.LogError, "restore data: "+err.Error())
			}
			if wasRunning {
				if err := h.startRoles(context.WithoutCancel(ctx), s, "main"); err != nil {
					r.Log(task.LogError, "start previous build: "+err.Error())
				}
			}
			h.finishHistory(hist, "rolled_back", cause.Error(), params)
			h.pruneBackups(context.WithoutCancel(ctx), s, opts.Backup.Keep)
			return cause
		}
		r.Step(stepTitle("start"), "")
		if err := h.startRoles(ctx, s, "main"); err != nil {
			return rollback(err)
		}
		r.Step(stepTitle("health"), "")
		version, err := h.waitHealthy(ctx, s, l, timeout)
		if err != nil {
			return rollback(err)
		}
		if version != "" {
			params["to"] = version
		}
		r.Log(task.LogSuccess, "healthy, version="+version)
		if !wasRunning {
			r.Log(task.LogInfo, "server was stopped before the update and is running now")
		}
		uploads := filepath.Join(s.InstallDir, filepath.FromSlash(gameUploadDir))
		if abs, _ := filepath.Abs(candidate); strings.HasPrefix(abs, uploads+string(os.PathSeparator)) {
			_ = os.Remove(abs)
		}
		h.finishHistory(hist, "success", "", params)
		h.pruneBackups(context.WithoutCancel(ctx), s, opts.Backup.Keep)
		return nil
	})
}

// ---- 资源镜像（tools/resource-server）----

type resourceManifestInfo struct {
	Version   int
	Revision  int
	Objects   int
	Bytes     int64
	Masters   int
	Published bool
	PubVer    int
	PubRev    int
}

type resourceManifestCache struct {
	mod       time.Time
	activeMod time.Time
	info      resourceManifestInfo
}

var resourceManifests = struct {
	sync.Mutex
	m map[string]*resourceManifestCache
}{m: map[string]*resourceManifestCache{}}

// readResourceManifest 读取资源数据目录的候选清单（manifest.json）与已发布版本（active.json → versions/<sha>.json）。
// 清单有十几 MB，按两个文件的修改时间缓存。
func readResourceManifest(root string) (*resourceManifestInfo, error) {
	path := filepath.Join(root, "manifest.json")
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	var activeMod time.Time
	if ast, err := os.Stat(filepath.Join(root, "active.json")); err == nil {
		activeMod = ast.ModTime()
	}
	resourceManifests.Lock()
	c, ok := resourceManifests.m[root]
	resourceManifests.Unlock()
	if ok && c.mod.Equal(st.ModTime()) && c.activeMod.Equal(activeMod) {
		info := c.info
		return &info, nil
	}
	type manifestDoc struct {
		Version  int `json:"version"`
		Revision int `json:"revision"`
		Objects  []struct {
			Size int64 `json:"size"`
		} `json:"objects"`
		Masters []json.RawMessage `json:"masters"`
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m manifestDoc
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	info := resourceManifestInfo{Version: m.Version, Revision: m.Revision, Objects: len(m.Objects), Masters: len(m.Masters)}
	for _, o := range m.Objects {
		info.Bytes += o.Size
	}
	var pub struct {
		Manifest string `json:"manifest"`
	}
	if raw, err := os.ReadFile(filepath.Join(root, "active.json")); err == nil && json.Unmarshal(raw, &pub) == nil && pub.Manifest != "" && filepath.Base(pub.Manifest) == pub.Manifest {
		if f, err := os.Open(filepath.Join(root, "versions", pub.Manifest)); err == nil {
			var head struct {
				Version  int `json:"version"`
				Revision int `json:"revision"`
			}
			if json.NewDecoder(bufio.NewReader(f)).Decode(&head) == nil {
				info.Published = true
				info.PubVer, info.PubRev = head.Version, head.Revision
			}
			_ = f.Close()
		}
	}
	resourceManifests.Lock()
	resourceManifests.m[root] = &resourceManifestCache{mod: st.ModTime(), activeMod: activeMod, info: info}
	resourceManifests.Unlock()
	return &info, nil
}

// GetResource 资源镜像：清单、发布状态、下载进度、/health 与服务端加载的资源版本。
func (h *GameHostingUsecase) GetResource(ctx context.Context, id string) (*v1.GameServerResource, error) {
	s, ha, l, opts, err := h.hosted(ctx, id)
	if err != nil {
		return nil, err
	}
	if !hostCapable(ha, "resource") {
		return nil, ErrGameNoResourceServer
	}
	out := &v1.GameServerResource{
		Hosted: opts.ResourceServer,
		Root:   firstNonEmpty(opts.ResourceRoot, gakumasResourceRoot(s.InstallDir)),
		Task:   h.latestTask(ctx, s.ID, gameTaskResource),
	}
	if st, err := os.Stat(l.ResExe); err == nil && !st.IsDir() {
		out.Executable = true
	}
	if st := cachedStatusOf(s); st != nil {
		var detail struct {
			Resource json.RawMessage `json:"resource"`
		}
		if json.Unmarshal([]byte(s.Status), &detail) == nil && len(detail.Resource) > 0 {
			out.ServerResource = JSONValue(detail.Resource)
		}
	}
	if out.Root != "" {
		if m, err := readResourceManifest(out.Root); err == nil {
			out.Version, out.Revision, out.Objects, out.Bytes, out.Masters = int32(m.Version), int32(m.Revision), int32(m.Objects), m.Bytes, int32(m.Masters)
			out.Published, out.PublishedVersion, out.PublishedRevision = m.Published, int32(m.PubVer), int32(m.PubRev)
		} else {
			out.Error = err.Error()
		}
		if raw, err := os.ReadFile(filepath.Join(out.Root, "progress.json")); err == nil {
			out.Progress = JSONValue(raw)
		}
	}
	if opts.ResourceServer && opts.ResourceListen != "" {
		if v, _, err := netprobe.GetJSON(ctx, "http://"+netprobe.DialAddr(opts.ResourceListen)+"/health", 3*time.Second); err == nil {
			out.Health = anyValue(v)
		} else {
			out.HealthError = err.Error()
		}
	}
	return out, nil
}

// RunResourceTask 运行资源服务器的显式任务：verify 完整重校验本地对象；update 访问官方目录、下载全部对象并发布新版本
// （成功后重启托管的资源服务器，让它分发新版本）。
func (h *GameHostingUsecase) RunResourceTask(ctx context.Context, req *v1.RunGameServerResourceTaskRequest) (string, error) {
	s, ha, l, opts, err := h.hosted(ctx, req.Id)
	if err != nil {
		return "", err
	}
	if !hostCapable(ha, "resource") {
		return "", ErrGameNoResourceServer
	}
	if _, err := os.Stat(l.ResExe); err != nil {
		return "", response.BadRequest("服务端目录里没有资源服务器可执行文件")
	}
	root := firstNonEmpty(opts.ResourceRoot, gakumasResourceRoot(s.InstallDir))
	if root == "" {
		return "", response.BadRequest("没有资源数据目录")
	}
	args := []string{}
	typ, title := "", ""
	switch req.Action {
	case "verify":
		args = append(args, "verify", "-root", root)
		typ, title = gameTaskResourceVerify, "校验资源"
	case "update":
		args = append(args, "update", "-root", root)
		if p := strings.TrimSpace(req.MasterMetadata); p != "" {
			if !filepath.IsAbs(p) {
				return "", response.BadRequest("主数据元信息文件必须是绝对路径")
			}
			if _, err := os.Stat(p); err != nil {
				return "", response.BadRequest("主数据元信息文件不存在")
			}
			args = append(args, "-master-metadata", p)
		}
		typ, title = gameTaskResourceUpdate, "更新资源"
	default:
		return "", ErrGameServerInvalid
	}
	hist := h.history(ctx, s.ID, "resource", req.Action, map[string]string{"root": root}, "running", "")
	steps := []string{"run"}
	if req.Action == "update" && opts.ResourceServer {
		steps = append(steps, "restart")
	}
	return h.submitTask(ctx, s, typ, title, steps, true, 0, func(ctx context.Context, r task.Reporter) error {
		r.Step(stepTitle("run"), strings.Join(args, " "))
		cmd := exec.CommandContext(ctx, l.ResExe, args...)
		cmd.Dir = s.InstallDir
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			h.finishHistory(hist, "failed", err.Error(), nil)
			return err
		}
		cmd.Stderr = cmd.Stdout
		if err := cmd.Start(); err != nil {
			h.finishHistory(hist, "failed", err.Error(), nil)
			return err
		}
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			level := task.LogInfo
			if strings.Contains(line, "level=ERROR") || strings.Contains(line, "level=WARN") {
				level = task.LogWarn
			}
			r.Log(level, line)
		}
		if err := cmd.Wait(); err != nil {
			h.finishHistory(hist, "failed", err.Error(), nil)
			return err
		}
		params := map[string]string{"root": root}
		if m, err := readResourceManifest(root); err == nil {
			params["version"] = itoa(m.Version)
			params["revision"] = itoa(m.Revision)
			params["objects"] = itoa(m.Objects)
		}
		if req.Action == "update" && opts.ResourceServer && h.processState(s, "resource") == GameStateRunning {
			r.Step(stepTitle("restart"), "")
			if err := h.stopRoles(ctx, s, "resource", false); err == nil {
				if err := h.startRoles(ctx, s, "resource"); err != nil {
					r.Log(task.LogError, "start resource server: "+err.Error())
				}
			}
		}
		h.finishHistory(hist, "success", "", params)
		return nil
	})
}
