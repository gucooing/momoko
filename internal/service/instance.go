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

type InstanceService struct {
	v1.UnimplementedInstanceManagerServer

	uc *biz.InstanceUsecase
}

func NewInstanceService(uc *biz.InstanceUsecase) *InstanceService {
	return &InstanceService{
		uc: uc,
	}
}

// Routes 原始 HTTP 路由与它们的鉴权。
func (i *InstanceService) Routes() []access.Route {
	return []access.Route{
		{Path: biz.InstanceWsPath, Rule: access.ForPermission(string(constant.Instance)), Handler: websocket.Handler(i.RunInstanceWsConn)},
	}
}

func (i *InstanceService) GetInstanceTypes(ctx context.Context, req *v1.GetInstanceTypesRequest) (*v1.GetInstanceTypesResponse, error) {
	userID := ""
	if authCtx, ok := auth.FromContext(ctx); ok {
		userID = authCtx.UserID
	}
	types, err := i.uc.GetTypes(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &v1.GetInstanceTypesResponse{Types: types}, nil
}

func (i *InstanceService) CreateInstanceType(ctx context.Context, req *v1.CreateInstanceTypeRequest) (*v1.CreateInstanceTypeResponse, error) {
	typeInfo, err := i.uc.CreateType(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.CreateInstanceTypeResponse{Type: typeInfo}, nil
}

func (i *InstanceService) UpdateInstanceType(ctx context.Context, req *v1.UpdateInstanceTypeRequest) (*v1.UpdateInstanceTypeResponse, error) {
	typeInfo, err := i.uc.UpdateType(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateInstanceTypeResponse{Type: typeInfo}, nil
}

func (i *InstanceService) DelInstanceType(ctx context.Context, req *v1.DelInstanceTypeRequest) (*v1.DelInstanceTypeResponse, error) {
	n, err := i.uc.DeleteType(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.DelInstanceTypeResponse{UncategorizedApps: n}, nil
}

func (i *InstanceService) GetInstances(ctx context.Context, req *v1.GetInstancesRequest) (*v1.GetInstancesResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.GetInstances(ctx, req, authCtx.UserID)
}

func (i *InstanceService) GetInstanceTags(ctx context.Context, req *v1.GetInstanceTagsRequest) (*v1.GetInstanceTagsResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	tags, err := i.uc.GetInstanceTags(ctx, authCtx.UserID)
	if err != nil {
		return nil, err
	}
	return &v1.GetInstanceTagsResponse{Tags: tags}, nil
}

func (i *InstanceService) GetInstanceEvents(ctx context.Context, req *v1.GetInstanceEventsRequest) (*v1.GetInstanceEventsResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	events, err := i.uc.GetInstanceEvents(ctx, authCtx.UserID, req)
	if err != nil {
		return nil, err
	}
	return &v1.GetInstanceEventsResponse{Events: events}, nil
}

func (i *InstanceService) CreateInstance(ctx context.Context, req *v1.CreateInstanceRequest) (*v1.CreateInstanceResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	info, err := i.uc.CreateInstance(ctx, req, authCtx.UserID)
	if err != nil {
		return nil, err
	}
	return &v1.CreateInstanceResponse{Info: info}, nil
}

func (i *InstanceService) DelInstance(ctx context.Context, req *v1.DelInstanceRequest) (*v1.DelInstanceResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	if err := i.uc.DeleteInstance(ctx, authCtx.UserID, req.Id); err != nil {
		return nil, err
	}
	return &v1.DelInstanceResponse{}, nil
}

func (i *InstanceService) UpdateInstance(ctx context.Context, req *v1.UpdateInstanceRequest) (*v1.UpdateInstanceResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	info, err := i.uc.UpdateInstance(ctx, req, authCtx.UserID)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateInstanceResponse{Info: info}, nil
}

func (i *InstanceService) GetInstanceInfo(ctx context.Context, req *v1.GetInstanceInfoRequest) (*v1.GetInstanceInfoResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	info, err := i.uc.GetInstanceByUserID(ctx, authCtx.UserID, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetInstanceInfoResponse{Info: info}, nil
}

func (i *InstanceService) GetInstanceStats(ctx context.Context, req *v1.GetInstanceStatsRequest) (*v1.GetInstanceStatsResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.GetInstanceStats(ctx, authCtx.UserID, req.Id)
}

func (i *InstanceService) StartInstance(ctx context.Context, req *v1.StartInstanceRequest) (*v1.StartInstanceResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	info, err := i.uc.StartInstance(ctx, authCtx.UserID, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.StartInstanceResponse{Info: info}, nil
}

func (i *InstanceService) StopInstance(ctx context.Context, req *v1.StopInstanceRequest) (*v1.StopInstanceResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	if err := i.uc.StopInstance(ctx, authCtx.UserID, req.Id, req.Force); err != nil {
		return nil, err
	}
	return &v1.StopInstanceResponse{}, nil
}

func (i *InstanceService) RestartInstance(ctx context.Context, req *v1.RestartInstanceRequest) (*v1.RestartInstanceResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	if err := i.uc.RestartInstance(ctx, authCtx.UserID, req.Id, req.Force); err != nil {
		return nil, err
	}
	return &v1.RestartInstanceResponse{}, nil
}

func (i *InstanceService) DelInstanceLog(ctx context.Context, req *v1.DelInstanceLogRequest) (*v1.DelInstanceLogResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	if err := i.uc.DelInstanceLog(ctx, authCtx.UserID, req.Id); err != nil {
		return nil, err
	}
	return &v1.DelInstanceLogResponse{}, nil
}

func (i *InstanceService) GetInstanceFileList(ctx context.Context, req *v1.GetInstanceFileListRequest) (*v1.GetInstanceFileListResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.GetFileList(ctx, authCtx.UserID, req)
}

func (i *InstanceService) GetInstanceFileTree(ctx context.Context, req *v1.GetInstanceFileTreeRequest) (*v1.GetInstanceFileTreeResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.GetFileTree(ctx, authCtx.UserID, req)
}

func (i *InstanceService) CreateInstanceFile(ctx context.Context, req *v1.CreateInstanceFileRequest) (*v1.CreateInstanceFileResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.CreateFile(ctx, authCtx.UserID, req)
}

func (i *InstanceService) RenameInstanceFile(ctx context.Context, req *v1.RenameInstanceFileRequest) (*v1.RenameInstanceFileResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.RenameFile(ctx, authCtx.UserID, req)
}

func (i *InstanceService) CopyInstanceFile(ctx context.Context, req *v1.CopyInstanceFileRequest) (*v1.CopyInstanceFileResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.CopyFile(ctx, authCtx.UserID, req)
}

func (i *InstanceService) CutInstanceFile(ctx context.Context, req *v1.CutInstanceFileRequest) (*v1.CutInstanceFileResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.CutFile(ctx, authCtx.UserID, req)
}

func (i *InstanceService) BatchDeleteInstanceFile(ctx context.Context, req *v1.BatchDeleteInstanceFileRequest) (*v1.BatchDeleteInstanceFileResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.BatchDeleteFile(ctx, authCtx.UserID, req)
}

func (i *InstanceService) BatchCompressInstanceFile(ctx context.Context, req *v1.BatchCompressInstanceFileRequest) (*v1.BatchCompressInstanceFileResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.BatchCompressFile(ctx, authCtx.UserID, req)
}

func (i *InstanceService) UnzipInstanceFile(ctx context.Context, req *v1.UnzipInstanceFileRequest) (*v1.UnzipInstanceFileResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.UnzipFile(ctx, authCtx.UserID, req)
}

func (i *InstanceService) EditInstanceFile(ctx context.Context, req *v1.EditInstanceFileRequest) (*v1.EditInstanceFileResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.EditFile(ctx, authCtx.UserID, req)
}

func (i *InstanceService) CreateInstanceFileDownload(ctx context.Context, req *v1.InstanceFileDownloadRequest) (*v1.FileDownload, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.CreateFileDownload(ctx, who.UserID, req)
}

func (i *InstanceService) CreateInstanceFileUpload(ctx context.Context, req *v1.InstanceFileUploadRequest) (*v1.UploadInfo, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return i.uc.CreateFileUpload(ctx, who.UserID, req)
}

// RunInstanceWsConn 启动应用连接
func (i *InstanceService) RunInstanceWsConn(conn *websocket.Conn) {
	defer conn.Close()
	req := conn.Request()
	ctx := context.WithoutCancel(req.Context())
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		websocket.Message.Send(conn, "缺少参数")
		return
	}
	instanceId := req.URL.Query().Get("instanceID")
	core, err := i.uc.GetInstanceCore(ctx, authCtx.UserID, instanceId)
	if err != nil {
		websocket.Message.Send(conn, err.Error())
		return
	}
	i.uc.StartInstanceWsConn(conn, core)
}
