package service

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"momoko/pkg/access"
	"momoko/pkg/constant"
	nethttp "net/http"
	stdhttp "net/http"
	"regexp"
	"strconv"
	"sync"

	containertypes "github.com/docker/docker/api/types/container"
	"golang.org/x/net/websocket"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/pkg/response"
)

type DockerService struct {
	v1.UnimplementedDockerManagerServer

	uc *biz.DockerUsecase
}

func NewDockerService(uc *biz.DockerUsecase) *DockerService {
	return &DockerService{uc: uc}
}

// Routes 原始 HTTP 路由与它们的鉴权。
func (d *DockerService) Routes() []access.Route {
	return []access.Route{
		{Path: biz.DockerContainerLogsWSPath, Rule: access.ForPermission(string(constant.DockerView)), Handler: websocket.Handler(d.RunContainerLogsWsConn)},
		{Path: biz.DockerContainerExecWSPath, Rule: access.ForPermission(string(constant.DockerContainerManage)), Handler: websocket.Handler(d.RunContainerExecWsConn)},
		{Path: biz.DockerTaskWSPath, Rule: access.ForPermission(string(constant.DockerView)), Handler: websocket.Handler(d.RunTaskWsConn)},
		{Path: biz.DockerImageExportPath, Rule: access.ForPermission(string(constant.DockerImageManage)), Handler: stdhttp.HandlerFunc(d.ExportImages)},
		{Path: biz.DockerImageImportPath, Rule: access.ForPermission(string(constant.DockerImageManage)), Handler: stdhttp.HandlerFunc(d.ImportImages)},
	}
}

var exportNameRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// ExportImages 把 ?ids= 指定的镜像导出为 tar 下载（docker save）。
func (d *DockerService) ExportImages(w nethttp.ResponseWriter, r *nethttp.Request) {
	if r.Method != nethttp.MethodGet {
		w.WriteHeader(nethttp.StatusMethodNotAllowed)
		return
	}
	ids := r.URL.Query()["ids"]
	reader, err := d.uc.SaveImages(r.Context(), ids)
	if err != nil {
		response.WriteError(w, r, err)
		return
	}
	defer reader.Close()
	name := "images.tar"
	if len(ids) == 1 {
		if n := exportNameRe.ReplaceAllString(ids[0], "_"); n != "" {
			name = n + ".tar"
		}
	}
	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	_, _ = io.Copy(w, reader)
}

// ImportImages 从请求体里的 tar 导入镜像（docker load），返回导入的镜像。
func (d *DockerService) ImportImages(w nethttp.ResponseWriter, r *nethttp.Request) {
	if r.Method != nethttp.MethodPost {
		w.WriteHeader(nethttp.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	loaded, err := d.uc.LoadImages(r.Context(), r.Body)
	if err != nil {
		response.WriteError(w, r, err)
		return
	}
	body, _ := json.Marshal(response.Envelope{Code: 200, Data: map[string]any{"loaded": loaded}})
	w.Header().Set("Content-Type", "application/json")
	response.Write(w, r, body)
}

func (d *DockerService) DockerStatus(ctx context.Context, _ *v1.DockerStatusRequest) (*v1.DockerStatusResponse, error) {
	return d.uc.Status(ctx)
}

func (d *DockerService) GetDockerConfig(ctx context.Context, _ *v1.GetDockerConfigRequest) (*v1.GetDockerConfigResponse, error) {
	config, err := d.uc.Config(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetDockerConfigResponse{Config: config}, nil
}

func (d *DockerService) UpdateDockerConfig(ctx context.Context, req *v1.UpdateDockerConfigRequest) (*v1.UpdateDockerConfigResponse, error) {
	config, err := d.uc.UpdateConfig(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateDockerConfigResponse{Config: config}, nil
}

func (d *DockerService) TestDockerConfig(ctx context.Context, req *v1.TestDockerConfigRequest) (*v1.TestDockerConfigResponse, error) {
	status, err := d.uc.TestConfig(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.TestDockerConfigResponse{Status: status}, nil
}

func (d *DockerService) TestDockerRegistryAuth(ctx context.Context, req *v1.TestDockerRegistryAuthRequest) (*v1.TestDockerRegistryAuthResponse, error) {
	auth, err := d.uc.TestRegistryAuth(ctx, req.GetAuth())
	if err != nil {
		return nil, err
	}
	return &v1.TestDockerRegistryAuthResponse{Auth: auth}, nil
}

func (d *DockerService) ListDockerTasks(ctx context.Context, _ *v1.ListDockerTasksRequest) (*v1.ListDockerTasksResponse, error) {
	tasks, err := d.uc.Tasks(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ListDockerTasksResponse{Tasks: tasks}, nil
}

func (d *DockerService) ListDockerContainers(ctx context.Context, req *v1.ListDockerContainersRequest) (*v1.ListDockerContainersResponse, error) {
	return d.uc.ListContainers(ctx, req)
}

func (d *DockerService) GetDockerContainer(ctx context.Context, req *v1.GetDockerContainerRequest) (*v1.GetDockerContainerResponse, error) {
	info, err := d.uc.Container(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetDockerContainerResponse{Info: info}, nil
}

func (d *DockerService) GetDockerContainerStats(ctx context.Context, req *v1.GetDockerContainerStatsRequest) (*v1.GetDockerContainerStatsResponse, error) {
	stats, err := d.uc.ContainerStats(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetDockerContainerStatsResponse{Stats: stats}, nil
}

func (d *DockerService) CreateDockerContainer(ctx context.Context, req *v1.CreateDockerContainerRequest) (*v1.CreateDockerContainerResponse, error) {
	id, task, err := d.uc.CreateContainer(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.CreateDockerContainerResponse{Id: id, Task: task}, nil
}

func (d *DockerService) ListDockerContainerUsage(ctx context.Context, req *v1.ListDockerContainerUsageRequest) (*v1.ListDockerContainerUsageResponse, error) {
	items, err := d.uc.ContainersUsage(ctx, req.GetIds())
	if err != nil {
		return nil, err
	}
	return &v1.ListDockerContainerUsageResponse{Items: items}, nil
}

func (d *DockerService) ParseDockerCompose(_ context.Context, req *v1.ParseDockerComposeRequest) (*v1.ParseDockerComposeResponse, error) {
	services, err := d.uc.ParseCompose(req.GetContent())
	if err != nil {
		return nil, err
	}
	return &v1.ParseDockerComposeResponse{Services: services}, nil
}

func (d *DockerService) CancelDockerTask(ctx context.Context, req *v1.CancelDockerTaskRequest) (*v1.CancelDockerTaskResponse, error) {
	if err := d.uc.CancelTask(ctx, req.GetId()); err != nil {
		return nil, err
	}
	return &v1.CancelDockerTaskResponse{}, nil
}

func (d *DockerService) UpdateDockerContainer(ctx context.Context, req *v1.UpdateDockerContainerRequest) (*v1.UpdateDockerContainerResponse, error) {
	info, task, err := d.uc.UpdateContainer(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateDockerContainerResponse{Info: info, Task: task}, nil
}

func (d *DockerService) RecreateDockerContainer(ctx context.Context, req *v1.RecreateDockerContainerRequest) (*v1.RecreateDockerContainerResponse, error) {
	task, err := d.uc.RecreateContainer(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.RecreateDockerContainerResponse{Task: task}, nil
}

func (d *DockerService) StartDockerContainer(ctx context.Context, req *v1.StartDockerContainerRequest) (*v1.StartDockerContainerResponse, error) {
	if err := d.uc.StartContainer(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.StartDockerContainerResponse{}, nil
}

func (d *DockerService) StopDockerContainer(ctx context.Context, req *v1.StopDockerContainerRequest) (*v1.StopDockerContainerResponse, error) {
	if err := d.uc.StopContainer(ctx, req.Id, req.TimeoutSeconds); err != nil {
		return nil, err
	}
	return &v1.StopDockerContainerResponse{}, nil
}

func (d *DockerService) RestartDockerContainer(ctx context.Context, req *v1.RestartDockerContainerRequest) (*v1.RestartDockerContainerResponse, error) {
	if err := d.uc.RestartContainer(ctx, req.Id, req.TimeoutSeconds); err != nil {
		return nil, err
	}
	return &v1.RestartDockerContainerResponse{}, nil
}

func (d *DockerService) KillDockerContainer(ctx context.Context, req *v1.KillDockerContainerRequest) (*v1.KillDockerContainerResponse, error) {
	if err := d.uc.KillContainer(ctx, req.Id, req.Signal); err != nil {
		return nil, err
	}
	return &v1.KillDockerContainerResponse{}, nil
}

func (d *DockerService) PauseDockerContainer(ctx context.Context, req *v1.PauseDockerContainerRequest) (*v1.PauseDockerContainerResponse, error) {
	if err := d.uc.PauseContainer(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.PauseDockerContainerResponse{}, nil
}

func (d *DockerService) UnpauseDockerContainer(ctx context.Context, req *v1.UnpauseDockerContainerRequest) (*v1.UnpauseDockerContainerResponse, error) {
	if err := d.uc.UnpauseContainer(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.UnpauseDockerContainerResponse{}, nil
}

func (d *DockerService) RenameDockerContainer(ctx context.Context, req *v1.RenameDockerContainerRequest) (*v1.RenameDockerContainerResponse, error) {
	if err := d.uc.RenameContainer(ctx, req.Id, req.Name); err != nil {
		return nil, err
	}
	return &v1.RenameDockerContainerResponse{}, nil
}

func (d *DockerService) DeleteDockerContainer(ctx context.Context, req *v1.DeleteDockerContainerRequest) (*v1.DeleteDockerContainerResponse, error) {
	if err := d.uc.DeleteContainer(ctx, req.Id, req.Force, req.RemoveVolumes); err != nil {
		return nil, err
	}
	return &v1.DeleteDockerContainerResponse{}, nil
}

func (d *DockerService) ListDockerImages(ctx context.Context, req *v1.ListDockerImagesRequest) (*v1.ListDockerImagesResponse, error) {
	return d.uc.ListImages(ctx, req)
}

func (d *DockerService) GetDockerImage(ctx context.Context, req *v1.GetDockerImageRequest) (*v1.GetDockerImageResponse, error) {
	info, err := d.uc.Image(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetDockerImageResponse{Info: info}, nil
}

func (d *DockerService) PullDockerImage(ctx context.Context, req *v1.PullDockerImageRequest) (*v1.PullDockerImageResponse, error) {
	task, err := d.uc.PullImage(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.PullDockerImageResponse{Task: task}, nil
}

func (d *DockerService) UpdateDockerImageTags(ctx context.Context, req *v1.UpdateDockerImageTagsRequest) (*v1.UpdateDockerImageTagsResponse, error) {
	info, err := d.uc.UpdateImageTags(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateDockerImageTagsResponse{Info: info}, nil
}

func (d *DockerService) TagDockerImage(ctx context.Context, req *v1.TagDockerImageRequest) (*v1.TagDockerImageResponse, error) {
	if err := d.uc.TagImage(ctx, req.Id, req.Target); err != nil {
		return nil, err
	}
	return &v1.TagDockerImageResponse{}, nil
}

func (d *DockerService) DeleteDockerImage(ctx context.Context, req *v1.DeleteDockerImageRequest) (*v1.DeleteDockerImageResponse, error) {
	if err := d.uc.DeleteImage(ctx, req.Id, req.Force, req.PruneChildren); err != nil {
		return nil, err
	}
	return &v1.DeleteDockerImageResponse{}, nil
}

func (d *DockerService) ImageHistory(ctx context.Context, req *v1.ImageHistoryRequest) (*v1.ImageHistoryResponse, error) {
	items, err := d.uc.ImageHistory(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.ImageHistoryResponse{Items: items}, nil
}

func (d *DockerService) PruneDockerImages(ctx context.Context, req *v1.PruneDockerImagesRequest) (*v1.PruneDockerImagesResponse, error) {
	return d.uc.PruneImages(ctx, req.GetAll())
}

func (d *DockerService) SearchDockerImages(ctx context.Context, req *v1.SearchDockerImagesRequest) (*v1.SearchDockerImagesResponse, error) {
	items, err := d.uc.SearchImages(ctx, req.GetTerm(), req.GetLimit())
	if err != nil {
		return nil, err
	}
	return &v1.SearchDockerImagesResponse{Items: items}, nil
}

func (d *DockerService) PruneDockerNetworks(ctx context.Context, _ *v1.PruneDockerNetworksRequest) (*v1.PruneDockerNetworksResponse, error) {
	deleted, err := d.uc.PruneNetworks(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.PruneDockerNetworksResponse{Deleted: deleted}, nil
}

func (d *DockerService) ListDockerNetworks(ctx context.Context, req *v1.ListDockerNetworksRequest) (*v1.ListDockerNetworksResponse, error) {
	return d.uc.ListNetworks(ctx, req)
}

func (d *DockerService) GetDockerNetwork(ctx context.Context, req *v1.GetDockerNetworkRequest) (*v1.GetDockerNetworkResponse, error) {
	info, err := d.uc.Network(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GetDockerNetworkResponse{Info: info}, nil
}

func (d *DockerService) CreateDockerNetwork(ctx context.Context, req *v1.CreateDockerNetworkRequest) (*v1.CreateDockerNetworkResponse, error) {
	id, err := d.uc.CreateNetwork(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.CreateDockerNetworkResponse{Id: id}, nil
}

func (d *DockerService) UpdateDockerNetwork(ctx context.Context, req *v1.UpdateDockerNetworkRequest) (*v1.UpdateDockerNetworkResponse, error) {
	info, task, err := d.uc.UpdateNetwork(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateDockerNetworkResponse{Info: info, Task: task}, nil
}

func (d *DockerService) RecreateDockerNetwork(ctx context.Context, req *v1.RecreateDockerNetworkRequest) (*v1.RecreateDockerNetworkResponse, error) {
	task, err := d.uc.RecreateNetwork(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.RecreateDockerNetworkResponse{Task: task}, nil
}

func (d *DockerService) DeleteDockerNetwork(ctx context.Context, req *v1.DeleteDockerNetworkRequest) (*v1.DeleteDockerNetworkResponse, error) {
	if err := d.uc.DeleteNetwork(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteDockerNetworkResponse{}, nil
}

func (d *DockerService) ConnectDockerNetwork(ctx context.Context, req *v1.ConnectDockerNetworkRequest) (*v1.ConnectDockerNetworkResponse, error) {
	if err := d.uc.ConnectNetwork(ctx, req); err != nil {
		return nil, err
	}
	return &v1.ConnectDockerNetworkResponse{}, nil
}

func (d *DockerService) DisconnectDockerNetwork(ctx context.Context, req *v1.DisconnectDockerNetworkRequest) (*v1.DisconnectDockerNetworkResponse, error) {
	if err := d.uc.DisconnectNetwork(ctx, req); err != nil {
		return nil, err
	}
	return &v1.DisconnectDockerNetworkResponse{}, nil
}

func (d *DockerService) RunContainerLogsWsConn(conn *websocket.Conn) {
	defer conn.Close()

	req := conn.Request()
	ctx, cancel := context.WithCancel(context.WithoutCancel(req.Context()))
	defer cancel()
	go func() {
		for {
			var discard []byte
			if err := websocket.Message.Receive(conn, &discard); err != nil {
				cancel()
				return
			}
		}
	}()

	query := req.URL.Query()
	timestamps, _ := strconv.ParseBool(query.Get("timestamps"))
	details, _ := strconv.ParseBool(query.Get("details"))
	reader, err := d.uc.ContainerLogs(ctx, query.Get("id"), containertypes.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Since:      query.Get("since"),
		Until:      query.Get("until"),
		Timestamps: timestamps,
		Follow:     true,
		Tail:       query.Get("tail"),
		Details:    details,
	})
	if err != nil {
		_ = websocket.Message.Send(conn, err.Error())
		return
	}
	defer reader.Close()

	sendDockerReader(conn, reader)
}

func (d *DockerService) RunContainerExecWsConn(conn *websocket.Conn) {
	defer conn.Close()

	req := conn.Request()
	ctx, cancel := context.WithCancel(context.WithoutCancel(req.Context()))
	defer cancel()

	query := req.URL.Query()
	tty := true
	if value := query.Get("tty"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err == nil {
			tty = parsed
		}
	}
	cmd := query["cmd"]
	if len(cmd) == 0 {
		cmd = []string{"/bin/sh"}
	}
	execID, err := d.uc.CreateExec(ctx, query.Get("id"), containertypes.ExecOptions{
		Cmd:          cmd,
		Env:          query["env"],
		User:         query.Get("user"),
		WorkingDir:   query.Get("working_dir"),
		Tty:          tty,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
	})
	if err != nil {
		_ = websocket.Message.Send(conn, err.Error())
		return
	}
	session, err := d.uc.AttachExec(ctx, execID, containertypes.ExecAttachOptions{Tty: tty})
	if err != nil {
		_ = websocket.Message.Send(conn, err.Error())
		return
	}
	if session.Closer != nil {
		defer session.Closer()
	}

	done := make(chan struct{})
	var once sync.Once
	closeDone := func() {
		once.Do(func() {
			cancel()
			close(done)
		})
	}
	go func() {
		defer closeDone()
		sendDockerReader(conn, session.Reader)
	}()
	go func() {
		defer closeDone()
		for {
			var input []byte
			if err := websocket.Message.Receive(conn, &input); err != nil {
				return
			}
			if _, err := session.Writer.Write(input); err != nil {
				return
			}
		}
	}()
	<-done
}

func (d *DockerService) RunTaskWsConn(conn *websocket.Conn) {
	defer conn.Close()

	req := conn.Request()
	ctx, cancel := context.WithCancel(context.WithoutCancel(req.Context()))
	defer cancel()
	go func() {
		for {
			var discard []byte
			if err := websocket.Message.Receive(conn, &discard); err != nil {
				cancel()
				return
			}
		}
	}()

	ch, unsubscribe, err := d.uc.SubscribeTask(ctx, req.URL.Query().Get("task_id"))
	if err != nil {
		_ = websocket.Message.Send(conn, err.Error())
		return
	}
	defer unsubscribe()

	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-ch:
			if !ok {
				return
			}
			if event.Message != "" {
				if err := websocket.Message.Send(conn, event.Message); err != nil {
					return
				}
			}
			if event.Error != "" {
				if err := websocket.Message.Send(conn, event.Error); err != nil {
					return
				}
			}
		}
	}
}

func sendDockerReader(conn *websocket.Conn, reader io.Reader) {
	buf := make([]byte, 32*1024)
	for {
		n, err := reader.Read(buf)
		if n > 0 {
			if sendErr := websocket.Message.Send(conn, buf[:n]); sendErr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}
