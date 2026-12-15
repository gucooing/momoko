package service

import (
	"context"
	"fmt"

	"golang.org/x/net/websocket"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/pkg/access"
	"momoko/pkg/auth"
	"momoko/pkg/constant"
	"momoko/pkg/termws"
)

type TerminalService struct {
	v1.UnimplementedTerminalServiceServer

	uc *biz.TerminalUsecase
}

func NewTerminalService(uc *biz.TerminalUsecase) *TerminalService {
	return &TerminalService{uc: uc}
}

// Routes 接入终端会话的 WebSocket 与它们的鉴权。
func (s *TerminalService) Routes() []access.Route {
	return []access.Route{
		{Path: biz.TerminalShellAttachPath, Rule: access.ForPermission(string(constant.Shell)), Handler: websocket.Handler(s.attachShell)},
		{Path: biz.TerminalSSHAttachPath, Rule: access.ForLogin(), Handler: websocket.Handler(s.attachSSH)},
	}
}

func (s *TerminalService) ListTerminalShells(context.Context, *v1.ListTerminalShellsRequest) (*v1.ListTerminalShellsResponse, error) {
	return &v1.ListTerminalShellsResponse{Shells: s.uc.Shells()}, nil
}

func (s *TerminalService) OpenShellTerminal(_ context.Context, req *v1.OpenShellTerminalRequest) (*v1.TerminalSession, error) {
	return s.uc.OpenShell(req.GetCwd(), req.GetShell())
}

func (s *TerminalService) OpenSSHTerminal(ctx context.Context, req *v1.OpenSSHTerminalRequest) (*v1.TerminalSession, error) {
	a, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return s.uc.OpenSSH(ctx, a.UserID, req.GetHostId())
}

func (s *TerminalService) ListTerminals(context.Context, *v1.ListTerminalsRequest) (*v1.ListTerminalsResponse, error) {
	return &v1.ListTerminalsResponse{Sessions: s.uc.List()}, nil
}

func (s *TerminalService) CloseTerminal(_ context.Context, req *v1.CloseTerminalRequest) (*v1.CloseTerminalResponse, error) {
	if err := s.uc.Close(req.GetId()); err != nil {
		return nil, err
	}
	return &v1.CloseTerminalResponse{}, nil
}

func (s *TerminalService) GetTerminalSettings(ctx context.Context, _ *v1.GetTerminalSettingsRequest) (*v1.TerminalSettings, error) {
	return s.uc.Settings(ctx)
}

func (s *TerminalService) UpdateTerminalSettings(ctx context.Context, req *v1.TerminalSettings) (*v1.TerminalSettings, error) {
	return s.uc.UpdateSettings(ctx, req)
}

func (s *TerminalService) attachShell(conn *websocket.Conn) {
	t, err := s.uc.Shell(conn.Request().URL.Query().Get("id"))
	serveTerminal(conn, t, err)
}

func (s *TerminalService) attachSSH(conn *websocket.Conn) {
	req := conn.Request()
	a, ok := auth.FromContext(req.Context())
	if !ok {
		serveTerminal(conn, nil, biz.ErrTokenInvalid)
		return
	}
	t, err := s.uc.SSH(req.Context(), a.UserID, req.URL.Query().Get("id"))
	serveTerminal(conn, t, err)
}

// serveTerminal 接不上时把原因写进终端再断开。
func serveTerminal(conn *websocket.Conn, t termws.Terminal, err error) {
	if err != nil {
		_ = websocket.Message.Send(conn, fmt.Sprintf("\x1b[31m%v\x1b[0m\r\n", err))
		_ = conn.Close()
		return
	}
	termws.Serve(conn, t)
}
