package biz

import (
	"context"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/pkg/common"
	"momoko/pkg/response"
	"momoko/pkg/shellcore"
	"momoko/pkg/sshcore"
	"momoko/pkg/termsession"
	"momoko/pkg/termws"
)

const (
	// TerminalShellAttachPath 接入本机终端会话的 WebSocket（?id=）。
	TerminalShellAttachPath = "/api/v1/terminal/shell/attach"
	// TerminalSSHAttachPath 接入 SSH 终端会话的 WebSocket（?id=）。
	TerminalSSHAttachPath = "/api/v1/terminal/ssh/attach"

	// 每个会话为重连回放保留的输出
	terminalReplayBytes = 256 << 10
	terminalIdleMin     = 1
	terminalIdleMax     = 24 * 60
)

// TerminalMeta 一个终端会话开在哪里：本机的哪种 shell、哪个目录，或者哪台 SSH 主机。
type TerminalMeta struct {
	Kind      v1.TerminalKind
	Cwd       string
	ShellName string
	HostID    string
	HostLabel string
}

// TerminalUsecase 节点上保持运行的终端会话。会话不分用户：有权限的人看到同一份。
type TerminalUsecase struct {
	config   ConfigRepo
	ssh      *OpenSSHUsecase
	sessions *termsession.Manager[TerminalMeta]
}

func NewTerminalUsecase(config ConfigRepo, ssh *OpenSSHUsecase) (*TerminalUsecase, func(), error) {
	uc := &TerminalUsecase{config: config, ssh: ssh}
	minutes, err := uc.idleMinutes(context.Background())
	if err != nil {
		return nil, nil, err
	}
	uc.sessions = termsession.New[TerminalMeta](terminalReplayBytes, time.Duration(minutes)*time.Minute)
	return uc, uc.sessions.Shutdown, nil
}

func (uc *TerminalUsecase) idleMinutes(ctx context.Context) (int32, error) {
	raw, err := uc.config.Get(ctx, common.ConfigTerminalIdleMinutes)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, err
	}
	return int32(n), nil
}

func terminalPB(s *termsession.Session[TerminalMeta]) *v1.TerminalSession {
	return &v1.TerminalSession{
		Id:         s.ID,
		Kind:       s.Meta.Kind,
		Cwd:        s.Meta.Cwd,
		HostId:     s.Meta.HostID,
		HostLabel:  s.Meta.HostLabel,
		ShellName:  s.Meta.ShellName,
		CreateTime: timestamppb.New(s.Created),
	}
}

// Shells 节点上现在能开的本机终端（每次重新找），默认的在最前。
func (uc *TerminalUsecase) Shells() []*v1.TerminalShell {
	list := shellcore.Profiles()
	out := make([]*v1.TerminalShell, 0, len(list))
	for _, p := range list {
		out = append(out, &v1.TerminalShell{Id: p.ID, Name: p.Name, Path: p.Path, IsDefault: p.Default})
	}
	return out
}

// OpenShell 在 cwd（空为主目录）里打开 shell 这种本机终端（空为默认的）。
func (uc *TerminalUsecase) OpenShell(cwd, shell string) (*v1.TerminalSession, error) {
	spec, profile, err := shellcore.Shell(cwd, shell)
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}
	proc, err := shellcore.Start(spec)
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}
	meta := TerminalMeta{Kind: v1.TerminalKind_TERMINAL_KIND_SHELL, Cwd: spec.Dir, ShellName: profile.Name}
	return terminalPB(uc.sessions.Start(meta, proc)), nil
}

// OpenCommand 用给定的 shell（shellName 是它显示的名字）打开本机终端，再敲入一条命令（空命令只打开终端）。
// 给别的模块用：Agent 的登录、安装。
func (uc *TerminalUsecase) OpenCommand(spec shellcore.Spec, shellName, command string) (*v1.TerminalSession, error) {
	proc, err := shellcore.Start(spec)
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}
	s := uc.sessions.Start(TerminalMeta{Kind: v1.TerminalKind_TERMINAL_KIND_SHELL, Cwd: spec.Dir, ShellName: shellName}, proc)
	if command != "" {
		if err := s.Write([]byte(command + "\r")); err != nil {
			s.Close()
			return nil, response.BadRequest(err.Error())
		}
	}
	return terminalPB(s), nil
}

// OpenSSH 连接用户能访问的一台主机并打开终端。
func (uc *TerminalUsecase) OpenSSH(ctx context.Context, userID, hostID string) (*v1.TerminalSession, error) {
	cfg, label, err := uc.ssh.TerminalTarget(ctx, userID, hostID)
	if err != nil {
		return nil, err
	}
	sh, err := sshcore.Open(ctx, cfg)
	if err != nil {
		return nil, response.BadRequest(err.Error())
	}
	meta := TerminalMeta{Kind: v1.TerminalKind_TERMINAL_KIND_SSH, HostID: hostID, HostLabel: label}
	return terminalPB(uc.sessions.Start(meta, sh)), nil
}

// List 节点上正在运行的终端会话。
func (uc *TerminalUsecase) List() []*v1.TerminalSession {
	list := uc.sessions.List()
	out := make([]*v1.TerminalSession, 0, len(list))
	for _, s := range list {
		out = append(out, terminalPB(s))
	}
	return out
}

// Close 结束一个终端会话。
func (uc *TerminalUsecase) Close(id string) error {
	s, ok := uc.sessions.Get(id)
	if !ok {
		return ErrTerminalEnded
	}
	s.Close()
	return nil
}

func (uc *TerminalUsecase) Settings(ctx context.Context) (*v1.TerminalSettings, error) {
	minutes, err := uc.idleMinutes(ctx)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.TerminalSettings{IdleMinutes: minutes}, nil
}

// UpdateSettings 改无连接超时，作用于全部会话。
func (uc *TerminalUsecase) UpdateSettings(ctx context.Context, in *v1.TerminalSettings) (*v1.TerminalSettings, error) {
	if in.IdleMinutes < terminalIdleMin || in.IdleMinutes > terminalIdleMax {
		return nil, ErrTerminalIdleInvalid
	}
	if err := uc.config.BatchUpdate(ctx, map[common.ConfigKey]string{
		common.ConfigTerminalIdleMinutes: strconv.Itoa(int(in.IdleMinutes)),
	}); err != nil {
		return nil, ErrSystem(err)
	}
	uc.sessions.SetIdle(time.Duration(in.IdleMinutes) * time.Minute)
	return &v1.TerminalSettings{IdleMinutes: in.IdleMinutes}, nil
}

// Shell 要接入的本机终端会话。
func (uc *TerminalUsecase) Shell(id string) (termws.Terminal, error) {
	s, ok := uc.sessions.Get(id)
	if !ok || s.Meta.Kind != v1.TerminalKind_TERMINAL_KIND_SHELL {
		return nil, ErrTerminalEnded
	}
	return s, nil
}

// SSH 要接入的 SSH 终端会话：接入的人也要能访问这台主机。
func (uc *TerminalUsecase) SSH(ctx context.Context, userID, id string) (termws.Terminal, error) {
	s, ok := uc.sessions.Get(id)
	if !ok || s.Meta.Kind != v1.TerminalKind_TERMINAL_KIND_SSH {
		return nil, ErrTerminalEnded
	}
	if err := uc.ssh.CheckAccess(ctx, userID, s.Meta.HostID); err != nil {
		return nil, err
	}
	return s, nil
}
