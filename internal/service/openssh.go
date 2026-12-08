package service

import (
	"context"
	"momoko/pkg/access"
	"momoko/pkg/constant"

	"golang.org/x/net/websocket"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/pkg/auth"
)

type OpenSSHService struct {
	v1.UnimplementedOpenSSHManagerServer

	uc *biz.OpenSSHUsecase
}

func NewOpenSSHService(uc *biz.OpenSSHUsecase) *OpenSSHService {
	return &OpenSSHService{uc: uc}
}

// Routes 原始 HTTP 路由与它们的鉴权。
func (o *OpenSSHService) Routes() []access.Route {
	return []access.Route{
		{Path: biz.OpenSSHWSPath, Rule: access.ForLogin(), Handler: websocket.Handler(o.RunSSHWsConn)},
		{Path: biz.ShellWSPath, Rule: access.ForPermission(string(constant.Shell)), Handler: websocket.Handler(o.RunShellWsConn)},
	}
}

func (o *OpenSSHService) GetSSHHosts(ctx context.Context, req *v1.GetSSHHostsRequest) (*v1.GetSSHHostsResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	infos, total, stats, err := o.uc.GetSSHHosts(ctx, req, authCtx.UserID)
	if err != nil {
		return nil, err
	}
	return &v1.GetSSHHostsResponse{
		Page:     req.Page,
		PageSize: req.PageSize,
		Total:    total,
		Infos:    infos,
		Stats:    stats,
	}, nil
}

func (o *OpenSSHService) CreateSSHHost(ctx context.Context, req *v1.CreateSSHHostRequest) (*v1.CreateSSHHostResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	info, err := o.uc.CreateSSHHost(ctx, req, authCtx.UserID)
	if err != nil {
		return nil, err
	}
	return &v1.CreateSSHHostResponse{Info: info}, nil
}

func (o *OpenSSHService) GetSSHHostInfo(ctx context.Context, req *v1.GetSSHHostInfoRequest) (*v1.GetSSHHostInfoResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	info, err := o.uc.GetSSHHostByUserID(ctx, authCtx.UserID, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetSSHHostInfoResponse{Info: info}, nil
}

func (o *OpenSSHService) UpdateSSHHost(ctx context.Context, req *v1.UpdateSSHHostRequest) (*v1.UpdateSSHHostResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	info, err := o.uc.UpdateSSHHost(ctx, req, authCtx.UserID)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateSSHHostResponse{Info: info}, nil
}

func (o *OpenSSHService) DeleteSSHHost(ctx context.Context, req *v1.DeleteSSHHostRequest) (*v1.DeleteSSHHostResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	if err := o.uc.DeleteSSHHost(ctx, authCtx.UserID, req.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteSSHHostResponse{}, nil
}

func (o *OpenSSHService) ShareSSHHost(ctx context.Context, req *v1.ShareSSHHostRequest) (*v1.ShareSSHHostResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	info, err := o.uc.ShareSSHHost(ctx, req, authCtx.UserID)
	if err != nil {
		return nil, err
	}
	return &v1.ShareSSHHostResponse{Info: info}, nil
}

func (o *OpenSSHService) TestSSHHost(ctx context.Context, req *v1.TestSSHHostRequest) (*v1.TestSSHHostResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return o.uc.TestSSHHost(ctx, authCtx.UserID, req)
}

func (o *OpenSSHService) TestSSHHosts(ctx context.Context, req *v1.TestSSHHostsRequest) (*v1.TestSSHHostsResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	results, err := o.uc.TestSSHHosts(ctx, authCtx.UserID, req.Ids)
	if err != nil {
		return nil, err
	}
	return &v1.TestSSHHostsResponse{Results: results}, nil
}

func (o *OpenSSHService) RunSSHWsConn(conn *websocket.Conn) {
	defer conn.Close()
	req := conn.Request()
	ctx := context.WithoutCancel(req.Context())
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		_ = websocket.Message.Send(conn, "缺少参数")
		return
	}
	hostID := req.URL.Query().Get("hostID")
	if hostID == "" {
		hostID = req.URL.Query().Get("id")
	}
	if hostID == "" {
		_ = websocket.Message.Send(conn, "缺少参数")
		return
	}
	_ = o.uc.StartSSHWebSocket(ctx, conn, authCtx.UserID, hostID)
}

// RunShellWsConn 本机终端：权限由 HTTP 过滤器按路径校验（shell:use）。
// ?cwd= 指定起始目录（如 Agent 会话的工作目录），不带就是主目录。
func (o *OpenSSHService) RunShellWsConn(conn *websocket.Conn) {
	defer conn.Close()
	req := conn.Request()
	if _, ok := auth.FromContext(req.Context()); !ok {
		_ = websocket.Message.Send(conn, "缺少参数")
		return
	}
	_ = o.uc.StartShellWebSocket(conn, req.URL.Query().Get("cwd"))
}
