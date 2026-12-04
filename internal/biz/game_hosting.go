package biz

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	gcpu "github.com/shirou/gopsutil/v4/cpu"
	gmem "github.com/shirou/gopsutil/v4/mem"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	entgameserver "momoko/internal/data/ent/gen/gameserver"
	entschema "momoko/internal/data/ent/schema"
	"momoko/pkg/auth"
	"momoko/pkg/gobuild"
	"momoko/pkg/jsondoc"
	"momoko/pkg/netprobe"
	"momoko/pkg/response"
	"momoko/pkg/servercore"
	"momoko/pkg/task"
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
