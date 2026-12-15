package biz

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
	"momoko/internal/data/ent/gen"
	"momoko/internal/data/ent/gen/fileshare"
	"momoko/pkg/agentfs"
	"momoko/pkg/auth"
	"momoko/pkg/cache"
	"momoko/pkg/file"
	"momoko/pkg/response"
	"momoko/pkg/secretbox"
	"momoko/pkg/task"
	"momoko/pkg/ticket"
	"momoko/pkg/utils"
)

const (
	// DownloadPrefix 下载地址：/api/v1/downloads/{凭证}
	DownloadPrefix = "/api/v1/downloads/"
	// UploadPrefix 分片上传地址：PUT /api/v1/uploads/{上传}/{分片}
	UploadPrefix = "/api/v1/uploads/"
	// SharePrefix 分享下载地址：/s/{令牌}/{路径}
	SharePrefix = "/s/"

	UploadPeriod = 2 * time.Hour
	// DownloadTTL 下载凭证有效期（Agent 对话里的图片、长视频预览都靠它）
	DownloadTTL = 12 * time.Hour
	// ShareSessionTTL 分享访问会话有效期（限时分享下不晚于分享过期时间）
	ShareSessionTTL = 2 * time.Hour
	// fileServeTTL 来源预签名直链（302）的有效期
	fileServeTTL = 5 * time.Minute
	// shareExpiredRetention 过期满这么久的分享连同下载记录自动删除
	shareExpiredRetention = 30 * 24 * time.Hour
	// shareCountLimit / shareCountTimeout 统计文件夹分享大小时最多看的条目数与时长
	shareCountLimit   = 20000
	shareCountTimeout = 10 * time.Second
)

var uploadCache = cache.New[string, *file.ChunkedUpload](UploadPeriod) // 全局上传缓存

// ShareRecord 新建分享要写的内容。
type ShareRecord struct {
	UserID       string
	Kind         string
	SourceID     string
	Path         string
	Name         string
	Size         uint64
	FileCount    int64
	Token        string
	Code         string
	Direct       bool
	ExpiresAt    *time.Time
	MaxDownloads int64
	Enabled      bool
}

// ShareSettings 分享可修改的设置。
type ShareSettings struct {
	Name         string
	Code         string
	Direct       bool
	ExpiresAt    *time.Time
	MaxDownloads int64
	Enabled      bool
}

type FileRepo interface {
	GetOrCreate(ctx context.Context, userId string, info *file.ChunkedUpload) (*gen.FileUpload, error)
	WithTx(ctx context.Context, fn func(tx *gen.Tx) error) error
	Query(ctx context.Context, uid string) (*gen.FileUpload, error)
	QueryByUserID(ctx context.Context, userID, id string) (*gen.FileUpload, error)
	SaveChunkRecord(ctx context.Context, uploadID string, chunk uint64, hash string, size uint64) error
	ListStaleUploads(ctx context.Context, before time.Time) ([]*gen.FileUpload, error)
	DeleteUploadCascade(ctx context.Context, id string) error
	SetUploadCompleted(ctx context.Context, id string) error

	CreateShare(ctx context.Context, rec ShareRecord) (*gen.FileShare, error)
	ListShares(ctx context.Context, userID string, page, pageSize int64, keywords, status, kind string) ([]*gen.FileShare, int64, error)
	ShareStats(ctx context.Context, userID string) (*v1.ShareStats, error)
	GetShare(ctx context.Context, userID, id string) (*gen.FileShare, error)
	GetShareByToken(ctx context.Context, token string) (*gen.FileShare, error)
	UpdateShare(ctx context.Context, userID, id string, set ShareSettings) (*gen.FileShare, error)
	DeleteShare(ctx context.Context, userID, id string) error
	// RecordShareDownload 记一次计数下载（次数 +1 并写下载记录，redirect=是否 302 直链）。
	RecordShareDownload(ctx context.Context, shareID, ownerID string, redirect bool) error
	// DeleteSharesExpiredBefore 删除过期时间早于 before 的分享及其下载记录。
	DeleteSharesExpiredBefore(ctx context.Context, before time.Time) (int, error)

	CreateFileSource(ctx context.Context, userID, name, typ, configJSON string, enabled, redirect302 bool) (*gen.FileSource, error)
	// ListFileSources 列出文件来源：keywords 按名称模糊匹配，typ 为空表示不限类型，enabledOnly 只要启用的。
	ListFileSources(ctx context.Context, keywords, typ string, enabledOnly bool) ([]*gen.FileSource, error)
	GetFileSource(ctx context.Context, id string) (*gen.FileSource, error)
	UpdateFileSource(ctx context.Context, id, name, configJSON string, enabled, redirect302 bool) (*gen.FileSource, error)
	DeleteFileSource(ctx context.Context, id string) error
	SaveFileSourceTest(ctx context.Context, id string, res *v1.FileSourceTestResult) error
}

// Download 一张下载凭证对应的文件。
type Download struct {
	// SourceID 文件来源；空为本机（Path 为绝对路径）
	SourceID string
	Path     string
	// Inline 在浏览器里打开（预览），否则作为附件
	Inline bool
}

type downloadKey struct{}

// Downloads 下载凭证：登录的人登记要下载的文件，拿到的地址在凭证过期前可用。
type Downloads struct {
	tickets *ticket.Store[Download]
}

// NewDownloads 下载凭证表。
func NewDownloads() *Downloads {
	return &Downloads{tickets: ticket.New[Download](DownloadTTL)}
}

// Issue 给 userID 登记一张下载凭证。
func (d *Downloads) Issue(userID string, dl Download) (*v1.FileDownload, error) {
	id, err := d.tickets.Issue(userID, dl)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.FileDownload{
		Url:       DownloadPrefix + id,
		ExpiresAt: timestamppb.New(time.Now().Add(d.tickets.TTL())),
	}, nil
}

// Identify 认下载地址里的凭证，把要下载的文件放进上下文。
func (d *Downloads) Identify(ctx context.Context, r *http.Request) (context.Context, error) {
	_, dl, ok := d.tickets.Get(strings.TrimPrefix(r.URL.Path, DownloadPrefix))
	if !ok {
		return nil, ErrDownloadExpired
	}
	return context.WithValue(ctx, downloadKey{}, dl), nil
}

type FileUsecase struct {
	repo      FileRepo
	config    ConfigRepo // 分享链接用的对外地址
	box       *secretbox.Box
	tasks     *task.Manager
	downloads *Downloads
	// shareSessions 分享访问会话：值为分享 id
	shareSessions *ticket.Store[string]
}

// NewFileUsecase 创建文件操作用例。
func NewFileUsecase(repo FileRepo, config ConfigRepo, tasks *task.Manager, downloads *Downloads) *FileUsecase {
	if _, err := os.Stat(file.ServersPath); os.IsNotExist(err) {
		os.MkdirAll(file.ServersPath, 0o777)
	}
	// 远端来源上传的本地分片缓冲目录。
	os.MkdirAll(file.UploadBufferDir, 0o777)
	uc := &FileUsecase{
		repo:          repo,
		config:        config,
		box:           secretbox.New(auth.AuthSecretKey),
		tasks:         tasks,
		downloads:     downloads,
		shareSessions: ticket.New[string](ShareSessionTTL),
	}
	// 注册文件传输/收尾任务工厂（开机/重试时按 payload 重建对应来源的 Copier/Mover/收尾会话）。
	uc.registerTaskFactories()
	// 恢复本域未完成的一次性任务：复制/剪切=不可重入(重启即标失败)，远端上传收尾=可重入(重启续做)。
	_ = tasks.Resume(context.Background(), file.TaskTypeCopy, file.TaskTypeMove, file.TaskTypeUploadFinalize)
	// 上传会话清理是定时单例任务（开机随任务管理器启动），清理时一并删掉本地缓冲。
	gcTask := file.NewUploadGCTask(repo, uploadGCInterval, 2*UploadPeriod, uc.cancelStaleUpload)
	_ = tasks.EnsureSingleton(context.Background(), gcTask)
	_ = tasks.EnsureSingleton(context.Background(), &shareCleanupTask{repo: repo})
	return uc
}

// cancelStaleUpload 清理残留上传会话时删掉它的本地缓冲。
func (f *FileUsecase) cancelStaleUpload(ctx context.Context, row *gen.FileUpload) {
	uploader, err := f.uploaderFor(ctx, row.SourceID)
	if err != nil {
		return
	}
	_ = uploader.CancelUpload(ctx, uploadFromRow(row))
}

// registerTaskFactories 注册文件传输任务的重建工厂；store 解析（含解密/实例本地根）留在 biz。
func (f *FileUsecase) registerTaskFactories() {
	f.tasks.Register(file.TaskTypeCopy, func(ctx context.Context, rec *task.Record) (task.Task, error) {
		p, err := parseTransferPayload(rec)
		if err != nil {
			return nil, err
		}
		copier, err := f.copierForPayload(ctx, p)
		if err != nil {
			return nil, err
		}
		return file.NewCopyTask(metaFromRecord(rec), copier, p), nil
	})
	f.tasks.Register(file.TaskTypeMove, func(ctx context.Context, rec *task.Record) (task.Task, error) {
		p, err := parseTransferPayload(rec)
		if err != nil {
			return nil, err
		}
		mover, err := f.moverForPayload(ctx, p)
		if err != nil {
			return nil, err
		}
		return file.NewMoveTask(metaFromRecord(rec), mover, p), nil
	})
	f.tasks.Register(file.TaskTypeUploadFinalize, func(ctx context.Context, rec *task.Record) (task.Task, error) {
		var p file.FinalizePayload
		if err := json.Unmarshal(rec.Payload, &p); err != nil {
			return nil, err
		}
		row, err := f.repo.QueryByUserID(ctx, rec.UserID, p.UploadID)
		if err != nil {
			return nil, err
		}
		uploader, err := f.uploaderFor(ctx, row.SourceID)
		if err != nil {
			return nil, err
		}
		return file.NewFinalizeTask(metaFromRecord(rec), uploader, uploadFromRow(row), f.repo), nil
	})
}

// uploadGCInterval 是清理废弃上传会话的周期。
const uploadGCInterval = 30 * time.Minute

// storeFor 按来源 id 解析存储后端：空/"local" 为整机本地磁盘（系统级，含 Windows 盘符虚拟根），
// 否则从 file_source 表读取并解密配置后构造对应来源（本机目录 / OSS / FTP / WebDAV）。第二返回值为来源记录。
func (f *FileUsecase) storeFor(ctx context.Context, sourceID string) (file.Store, *gen.FileSource, error) {
	if sourceID == "" || sourceID == "local" {
		s, err := file.NewLocalStore(file.SystemPath)
		if err != nil {
			return nil, nil, ErrSystem(err)
		}
		return s, nil, nil
	}
	rec, err := f.repo.GetFileSource(ctx, sourceID)
	if err != nil {
		return nil, nil, ErrFileSourceNotFound
	}
	if !rec.Enabled {
		return nil, nil, ErrFileSourceDisabled
	}
	cfg, err := f.decryptedConfig(rec)
	if err != nil {
		return nil, rec, ErrSystem(err)
	}
	s, err := file.NewStore(cfg)
	if err != nil {
		return nil, rec, ErrSystem(err)
	}
	return s, rec, nil
}

// publicStore 是能让浏览器直传、并给出公开链接的来源（对象存储来源），存放头像与应用图片用。
type publicStore interface {
	file.Store
	file.Publisher
}

// publicStoreFor 按来源 id 构造存放公开图片用的来源：须为启用中的对象存储来源。
func (f *FileUsecase) publicStoreFor(ctx context.Context, sourceID string) (publicStore, error) {
	if sourceID == "" || sourceID == "local" {
		return nil, ErrStorageSourceType
	}
	store, _, err := f.storeFor(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	public, ok := store.(publicStore)
	if !ok {
		return nil, ErrStorageSourceType
	}
	return public, nil
}

// GetFileSystemList 获取文件列表（按来源）。
func (f *FileUsecase) GetFileSystemList(ctx context.Context, req *v1.GetFileSystemListRequest) (*v1.GetFileSystemListResponse, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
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
	// 远端来源的 List 不保证顺序：统一排序（目录在前，名称/修改时间/大小）。
	file.SortEntries(result, req.SortField, req.IsDesc)
	// 分页
	total := int64(len(result))
	pages := make([]*v1.FileEntryInfo, 0)
	start := (req.Page - 1) * req.PageSize
	end := req.Page * req.PageSize
	if start >= total || start < 0 {
		pages = nil
	} else {
		if end > total {
			end = total
		}
		pages = result[start:end]
	}
	// 只为当前页的目录统计直接子项数（本地来源）。
	file.FillChildCounts(ctx, store, pages)
	directory, err := store.DirInfo(ctx, req.Path)
	if err != nil {
		return nil, ErrSystem(err)
	}

	return &v1.GetFileSystemListResponse{
		Directory: directory,
		Items:     pages,
		Page:      req.Page,
		PageSize:  req.PageSize,
		Total:     total,
	}, nil
}

// GetFileSystemTree 列出指定目录的直接子项（懒加载，供编辑器文件树使用）。
func (f *FileUsecase) GetFileSystemTree(ctx context.Context, req *v1.GetFileSystemTreeRequest) (*v1.GetFileSystemTreeResponse, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	entries, err := store.List(ctx, req.Path, v1.FileSortField_FILE_SORT_FIELD_NAME, false)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.GetFileSystemTreeResponse{
		Path:  req.Path,
		Nodes: toTreeNodes(entries),
	}, nil
}

// toTreeNodes 把文件条目裁剪为目录树节点（仅名称/路径/是否目录）。
func toTreeNodes(entries []*v1.FileEntryInfo) []*v1.FileTreeNode {
	nodes := make([]*v1.FileTreeNode, 0, len(entries))
	for _, e := range entries {
		nodes = append(nodes, &v1.FileTreeNode{
			Name:  e.Name,
			Path:  e.Path,
			IsDir: e.IsDir,
		})
	}
	return nodes
}

// BatchDeleteFileSystem 批量删除文件。
func (f *FileUsecase) BatchDeleteFileSystem(ctx context.Context, req *v1.BatchDeleteFileSystemRequest) (*v1.BatchDeleteFileSystemResponse, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	return &v1.BatchDeleteFileSystemResponse{
		Items: store.Delete(ctx, req.Paths),
	}, nil
}

// BatchCompressFileSystem 压缩文件或目录（仅支持的来源）。
func (f *FileUsecase) BatchCompressFileSystem(ctx context.Context, req *v1.BatchCompressFileSystemRequest) (*v1.BatchCompressFileSystemResponse, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	archiver, ok := store.(file.Archiver)
	if !ok {
		return nil, ErrFileSourceUnsupported
	}
	outputPath, err := archiver.Compress(ctx, req.Paths, req.GetTargetPath())
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.BatchCompressFileSystemResponse{OutputPath: outputPath}, nil
}

// UnzipFileSystem 解压压缩包（仅支持的来源）。
func (f *FileUsecase) UnzipFileSystem(ctx context.Context, req *v1.UnzipFileSystemRequest) (*v1.UnzipFileSystemResponse, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	archiver, ok := store.(file.Archiver)
	if !ok {
		return nil, ErrFileSourceUnsupported
	}
	outputPath, err := archiver.Unzip(ctx, req.Path, req.GetTargetPath())
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.UnzipFileSystemResponse{OutputPath: outputPath}, nil
}

// CreateFileSystem 创建文件。
func (f *FileUsecase) CreateFileSystem(ctx context.Context, req *v1.CreateFileSystemRequest) (*v1.CreateFileSystemResponse, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	if err = store.Create(ctx, req.Info); err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.CreateFileSystemResponse{}, nil
}

// RenameFileSystem 重命名文件或目录。
func (f *FileUsecase) RenameFileSystem(ctx context.Context, req *v1.RenameFileSystemRequest) (*v1.RenameFileSystemResponse, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	path, err := store.Rename(ctx, req.Path, req.NewName)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.RenameFileSystemResponse{Path: path}, nil
}

func (f *FileUsecase) CopyFileSystem(ctx context.Context, userID string, req *v1.CopyFileSystemRequest) (*v1.CopyFileSystemResponse, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	copier, ok := store.(file.Copier)
	if !ok {
		return nil, ErrFileSourceUnsupported
	}
	payload := file.TransferPayload{SourceID: req.SourceId, Paths: req.Paths, Target: req.TargetPath}
	t := file.NewCopyTask(task.Meta{UserID: userID, Title: transferTitle("复制", req.Paths)}, copier, payload)
	info, err := submitTransfer(ctx, f.tasks, t)
	if err != nil {
		return nil, err
	}
	return &v1.CopyFileSystemResponse{Task: info}, nil
}

func (f *FileUsecase) CutFileSystem(ctx context.Context, userID string, req *v1.CutFileSystemRequest) (*v1.CutFileSystemResponse, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	mover, ok := store.(file.Mover)
	if !ok {
		return nil, ErrFileSourceUnsupported
	}
	payload := file.TransferPayload{SourceID: req.SourceId, Paths: req.Paths, Target: req.TargetPath}
	t := file.NewMoveTask(task.Meta{UserID: userID, Title: transferTitle("移动", req.Paths)}, mover, payload)
	info, err := submitTransfer(ctx, f.tasks, t)
	if err != nil {
		return nil, err
	}
	return &v1.CutFileSystemResponse{Task: info}, nil
}

func (f *FileUsecase) GetFileTask(ctx context.Context, userID, taskID string) (*v1.FileTaskInfo, error) {
	info, ok := f.tasks.Get(taskID)
	if !ok || info.UserID != userID {
		return nil, ErrFileTaskNotFound
	}
	return toFileTaskInfo(info), nil
}

// submitTransfer 提交一个复制/移动任务并返回其文件任务视图（系统/实例共用）。
func submitTransfer(ctx context.Context, mgr *task.Manager, t task.Task) (*v1.FileTaskInfo, error) {
	id, err := mgr.Submit(ctx, t)
	if err != nil {
		return nil, ErrSystem(err)
	}
	info, ok := mgr.Get(id)
	if !ok {
		return nil, ErrFileTaskNotFound
	}
	return toFileTaskInfo(info), nil
}

// storeForPayload 按传输任务的 payload 解析目标 Store：实例本地根优先，否则按系统来源 id。
func (f *FileUsecase) storeForPayload(ctx context.Context, p file.TransferPayload) (file.Store, error) {
	if p.BasePath != "" {
		s, err := file.NewLocalStore(p.BasePath)
		if err != nil {
			return nil, ErrSystem(err)
		}
		return s, nil
	}
	store, _, err := f.storeFor(ctx, p.SourceID)
	return store, err
}

func (f *FileUsecase) copierForPayload(ctx context.Context, p file.TransferPayload) (file.Copier, error) {
	store, err := f.storeForPayload(ctx, p)
	if err != nil {
		return nil, err
	}
	copier, ok := store.(file.Copier)
	if !ok {
		return nil, ErrFileSourceUnsupported
	}
	return copier, nil
}

func (f *FileUsecase) moverForPayload(ctx context.Context, p file.TransferPayload) (file.Mover, error) {
	store, err := f.storeForPayload(ctx, p)
	if err != nil {
		return nil, err
	}
	mover, ok := store.(file.Mover)
	if !ok {
		return nil, ErrFileSourceUnsupported
	}
	return mover, nil
}

func parseTransferPayload(rec *task.Record) (file.TransferPayload, error) {
	var p file.TransferPayload
	if err := json.Unmarshal(rec.Payload, &p); err != nil {
		return p, err
	}
	return p, nil
}

func metaFromRecord(rec *task.Record) task.Meta {
	return task.Meta{ID: rec.ID, Title: rec.Title, UserID: rec.UserID}
}

func transferTitle(verb string, paths []string) string {
	if len(paths) == 1 {
		return fmt.Sprintf("%s「%s」", verb, filepath.Base(paths[0]))
	}
	return fmt.Sprintf("%s %d 个项目", verb, len(paths))
}

func toFileTaskInfo(info *task.Info) *v1.FileTaskInfo {
	if info == nil {
		return nil
	}
	out := &v1.FileTaskInfo{
		TaskId:     info.ID,
		Operation:  info.Type,
		Status:     toFileTaskStatus(info.Status),
		Total:      info.Total,
		Finished:   info.Finished,
		Message:    info.Message,
		Items:      make([]*v1.FileOperationResult, 0, len(info.Results)),
		CreateTime: timestamppb.New(info.CreateTime),
	}
	for _, r := range info.Results {
		out.Items = append(out.Items, &v1.FileOperationResult{Path: r.Path, Success: r.Success, Message: r.Message})
	}
	if info.EndTime != nil {
		out.UpdateTime = timestamppb.New(*info.EndTime)
	} else {
		out.UpdateTime = timestamppb.New(info.CreateTime)
	}
	return out
}

func toFileTaskStatus(s task.Status) v1.FileTaskStatus {
	switch s {
	case task.StatusPending:
		return v1.FileTaskStatus_FILE_TASK_STATUS_PENDING
	case task.StatusRunning:
		return v1.FileTaskStatus_FILE_TASK_STATUS_RUNNING
	case task.StatusSuccess:
		return v1.FileTaskStatus_FILE_TASK_STATUS_SUCCESS
	default:
		// 失败/取消都映射为失败（FileTaskStatus 无取消态）。
		return v1.FileTaskStatus_FILE_TASK_STATUS_FAILED
	}
}

// EditFileSystemFile 覆盖保存文件内容。
func (f *FileUsecase) EditFileSystemFile(ctx context.Context, req *v1.EditFileSystemFileRequest) (*v1.EditFileSystemFileResponse, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	if len(req.Content) > file.MaxLoadFileSize {
		return nil, ErrSystem(fmt.Errorf("文件太大"))
	}
	if err = store.Write(ctx, req.Path, bytes.NewReader(req.Content), int64(len(req.Content))); err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.EditFileSystemFileResponse{}, nil
}

// CreateFileDownload 登记文件管理里一个文件的下载凭证。
func (f *FileUsecase) CreateFileDownload(ctx context.Context, userID string, req *v1.CreateFileDownloadRequest) (*v1.FileDownload, error) {
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	entry, err := store.Stat(ctx, req.Path)
	if err != nil || entry.IsDir {
		return nil, ErrFileNotExist
	}
	return f.downloads.Issue(userID, Download{
		SourceID: req.SourceId,
		Path:     req.Path,
		Inline:   req.Inline,
	})
}

// ServeDownload 送出下载凭证对应的文件：来源开了 302 且能预签名时跳到来源直链，否则由 momoko 串流（支持 Range）。
func (f *FileUsecase) ServeDownload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dl, ok := ctx.Value(downloadKey{}).(Download)
	if !ok {
		response.WriteError(w, r, ErrDownloadExpired)
		return
	}
	store, src, err := f.storeFor(ctx, dl.SourceID)
	if err != nil {
		response.WriteError(w, r, err)
		return
	}
	if src != nil && src.Redirect302 {
		if presigner, ok := store.(file.Presigner); ok {
			if u, err := presigner.Presign(ctx, dl.Path, dl.Inline, fileServeTTL); err == nil {
				http.Redirect(w, r, u, http.StatusFound)
				return
			}
		}
	}
	if err := file.ServeEntry(ctx, store, dl.Path, dl.Inline, w, r); err != nil {
		response.WriteError(w, r, ErrFileNotExist)
	}
}

// CreateFileUpload 开始文件管理里的一次上传：对象存储来源给预签名直传（momoko 只签名，不记这次上传）；
// 其余来源（上传经 momoko 落地）开始或续传上传会话。
func (f *FileUsecase) CreateFileUpload(ctx context.Context, userID string, req *v1.CreateFileUploadRequest) (*v1.UploadInfo, error) {
	if req.FileSize > math.MaxInt64 {
		return nil, ErrUploadRequestInvalid
	}
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	if du, ok := store.(file.DirectUploader); ok {
		d, err := du.StartDirectUpload(ctx, path.Join(req.Path, req.FileName), req.FileSize)
		if err != nil {
			return nil, ErrSystem(err)
		}
		direct := &v1.DirectUpload{
			PartSize:   d.PartSize,
			TotalParts: d.TotalParts,
			ExpiredAt:  timestamppb.New(time.Now().Add(file.UploadPresignTTL)),
		}
		if d.Put != nil {
			direct.PutUrl, direct.Headers = d.Put.URL, d.Put.Headers
		} else {
			direct.CreateUrl, direct.Headers = d.Create.URL, d.Create.Headers
		}
		return &v1.UploadInfo{FileSize: req.FileSize, Direct: direct}, nil
	}
	uploader, ok := store.(file.BufferedUploader)
	if !ok {
		return nil, ErrUploadRequestInvalid
	}
	// 本地类来源（整机 / 本机目录）落地到真实路径、分片缓冲在目标旁（便于原子 rename）；
	// 远端来源用逻辑路径、分片缓冲在统一临时目录（来源在接口内自行处理）。
	targetPath := req.Path
	bufferLocal := false
	if ls, ok := store.(*file.LocalStore); ok {
		// 上传文件夹时目标子目录可能还不存在：在来源范围内先建好
		if targetPath, err = ls.EnsureRealPath(req.Path); err != nil {
			return nil, ErrSystem(err)
		}
		bufferLocal = true
	}
	seed := file.NewChunkedUpload(req.Hash, targetPath, req.FileName, req.FileSize, bufferLocal)
	seed.SourceID = req.SourceId
	row, err := f.repo.GetOrCreate(ctx, userID, seed)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if row.Completed {
		return toUploadInfo(row, &file.Upload{}), nil
	}
	u := buildUpload(userID, row)
	if err := uploader.PrepareUpload(ctx, u); err != nil {
		return nil, ErrSystem(err)
	}
	uploadCache.Set(row.ID, &file.ChunkedUpload{FileUpload: row})
	return toUploadInfo(row, u), nil
}

// uploaderFor 按来源 id 取上传经 momoko 落地的来源（本地、FTP、WebDAV）；对象存储来源是直传，没有上传会话。
func (f *FileUsecase) uploaderFor(ctx context.Context, sourceID string) (file.BufferedUploader, error) {
	store, _, err := f.storeFor(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	uploader, ok := store.(file.BufferedUploader)
	if !ok {
		return nil, ErrUploadSessionNotFound
	}
	return uploader, nil
}

// uploadFromRow 由数据库行构造上传会话载体（不含分片地址，供取消/收尾的盲调用）。
func uploadFromRow(row *gen.FileUpload) *file.Upload {
	u := &file.Upload{
		ID:         row.ID,
		UserID:     row.UserID,
		Path:       row.Path,
		FileName:   row.FileName,
		FileSize:   row.FileSize,
		PartSize:   row.ChunkSize,
		TotalParts: row.TotalChunks,
		Uploaded:   map[uint64]string{},
	}
	for _, c := range row.Edges.Chunks {
		u.Uploaded[c.Chunk] = c.Hash
	}
	return u
}

// buildUpload 在 uploadFromRow 基础上注入各分片在 momoko 上的上传地址（供准备/状态）。
func buildUpload(userID string, row *gen.FileUpload) *file.Upload {
	u := uploadFromRow(row)
	u.UserID = userID
	u.PartURL = func(part uint64) string {
		return fmt.Sprintf("%s%s/%d", UploadPrefix, row.ID, part)
	}
	return u
}

// getChunkedUpload 取 userID 自己的缓冲型上传会话（分片写进缓冲）。
// 缓存未命中（如服务重启）时从数据库重建，使断点续传不依赖进程内缓存。
func (f *FileUsecase) getChunkedUpload(ctx context.Context, uploadID, userID string) (*file.ChunkedUpload, error) {
	if upload, ok := uploadCache.Get(uploadID); ok {
		if upload.FileUpload.UserID != userID {
			return nil, ErrUploadSessionNotFound
		}
		return upload, nil
	}
	info, err := f.repo.QueryByUserID(ctx, userID, uploadID)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, ErrUploadSessionNotFound
		}
		return nil, ErrSystem(err)
	}
	upload := &file.ChunkedUpload{FileUpload: info}
	uploadCache.Set(uploadID, upload)
	return upload, nil
}

// GetFileUploadStatus 返回上传会话的已传分片（以库里的分片表为准）与各分片地址（前端据此补传缺片）。
func (f *FileUsecase) GetFileUploadStatus(ctx context.Context, userID, uploadID string) (*v1.UploadInfo, error) {
	row, err := f.repo.QueryByUserID(ctx, userID, uploadID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if row.Completed || row.Cancel {
		return toUploadInfo(row, uploadFromRow(row)), nil
	}
	uploader, err := f.uploaderFor(ctx, row.SourceID)
	if err != nil {
		return nil, err
	}
	u := buildUpload(userID, row)
	if err := uploader.PrepareUpload(ctx, u); err != nil {
		return nil, ErrSystem(err)
	}
	return toUploadInfo(row, u), nil
}

// CompleteFileUpload 收尾上传会话：本地 rename 同步完成；FTP/WebDAV 要把缓冲整流推送过去，放进任务管理器异步执行，
// 返回非空 task 供前端轮询。
func (f *FileUsecase) CompleteFileUpload(ctx context.Context, userID, uploadID string) (*v1.FileTaskInfo, error) {
	row, err := f.repo.QueryByUserID(ctx, userID, uploadID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if row.Completed {
		return nil, nil
	}
	uploader, err := f.uploaderFor(ctx, row.SourceID)
	if err != nil {
		return nil, err
	}
	if fa, ok := uploader.(file.AsyncFinalizer); ok && fa.AsyncFinalize() {
		meta := task.Meta{UserID: userID, Title: "上传收尾「" + row.FileName + "」"}
		t := file.NewFinalizeTask(meta, uploader, uploadFromRow(row), f.repo)
		return submitTransfer(ctx, f.tasks, t)
	}
	if err := uploader.CompleteUpload(ctx, uploadFromRow(row)); err != nil {
		return nil, ErrSystem(err)
	}
	if err := f.repo.SetUploadCompleted(ctx, uploadID); err != nil {
		return nil, ErrSystem(err)
	}
	uploadCache.Del(uploadID)
	return nil, nil
}

// CancelFileUpload 取消上传会话：删掉缓冲，再标记取消并清缓存。
func (f *FileUsecase) CancelFileUpload(ctx context.Context, userID, uploadID string) error {
	row, err := f.repo.QueryByUserID(ctx, userID, uploadID)
	if err != nil {
		return ErrSystem(err)
	}
	if uploader, err := f.uploaderFor(ctx, row.SourceID); err == nil {
		_ = uploader.CancelUpload(ctx, uploadFromRow(row))
	}
	if err := f.repo.WithTx(ctx, func(tx *gen.Tx) error {
		_, e := tx.FileUpload.UpdateOneID(uploadID).SetCancel(true).ClearActive().Save(ctx)
		return e
	}); err != nil {
		return ErrSystem(err)
	}
	uploadCache.Del(uploadID)
	return nil
}

// PresignDirectUploadParts 给浏览器建好的对象存储分片上传签各片、合并与中止的地址（只签名，不请求桶）。
func (f *FileUsecase) PresignDirectUploadParts(ctx context.Context, req *v1.PresignDirectUploadPartsRequest) (*v1.DirectUploadParts, error) {
	if req.UploadId == "" || req.TotalParts == 0 || req.TotalParts > file.MaxOSSParts {
		return nil, ErrUploadRequestInvalid
	}
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	du, ok := store.(file.DirectUploader)
	if !ok {
		return nil, ErrUploadRequestInvalid
	}
	parts, err := du.PresignDirectParts(ctx, path.Join(req.Path, req.FileName), req.UploadId, req.TotalParts)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.DirectUploadParts{
		PartUrls:    parts.PartURLs,
		CompleteUrl: parts.CompleteURL,
		AbortUrl:    parts.AbortURL,
		ExpiredAt:   timestamppb.New(time.Now().Add(file.UploadPresignTTL)),
	}, nil
}

// ---- 业务模块的暂存上传 ----
//
// 别的模块（Agent 的附件与技能压缩包、客户端 Hook 包）要收一个文件时也走标准的分片上传：StageUpload 让文件传进
// 这个人自己的暂存目录 data/uploads/<用户>/<指纹>/<文件名>，模块用的时候按 uploadId 取走（TakeUpload）。

const (
	stagingDataDir = "data/uploads"
	// stagingTTL 传上来一直没取走的文件留多久。
	stagingTTL = 24 * time.Hour
)

// uploadHashPattern 上传的文件指纹：前端算的，拿来当暂存目录的名字。
var uploadHashPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)

// stagingDir 一个人传上来、还没取走的文件：按指纹分目录，同一个文件续传、再传一次直接用。
func stagingDir(userID string) string {
	root, err := filepath.Abs(stagingDataDir)
	if err != nil {
		root = stagingDataDir
	}
	return filepath.Join(root, userID)
}

// StageUpload 开始或续传一个文件到 userID 的暂存目录；同一个文件传完了的直接返回已完成。max 是这个用途允许的大小。
func (f *FileUsecase) StageUpload(ctx context.Context, userID, fileName string, fileSize int64, hash string, max int64) (*v1.UploadInfo, error) {
	name := path.Base(filepath.ToSlash(strings.TrimSpace(fileName)))
	if name == "" || name == "." || name == "/" {
		return nil, response.BadRequest("文件名不对")
	}
	if fileSize <= 0 {
		return nil, response.BadRequest("文件 " + name + " 是空的")
	}
	if fileSize > max {
		return nil, response.BadRequest(fmt.Sprintf("文件 %s 太大了，最多 %d MB", name, max>>20))
	}
	if !uploadHashPattern.MatchString(hash) {
		return nil, response.BadRequest("文件指纹不对")
	}
	dir := stagingDir(userID)
	sweepStaging(dir)
	store, err := file.NewLocalStore(dir)
	if err != nil {
		return nil, ErrSystem(err)
	}
	// 上传的目标是目录：收尾后文件在 <目录>/<文件名>
	seed := file.NewChunkedUpload(hash, filepath.Join(dir, hash), name, uint64(fileSize), true)
	row, err := f.repo.GetOrCreate(ctx, userID, seed)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if row.Completed {
		if agentfs.IsFile(filepath.Join(row.Path, row.FileName)) {
			return toUploadInfo(row, &file.Upload{}), nil
		}
		// 传完的文件已经被取走或清掉了：重新传
		if err := f.repo.DeleteUploadCascade(ctx, row.ID); err != nil {
			return nil, ErrSystem(err)
		}
		if row, err = f.repo.GetOrCreate(ctx, userID, seed); err != nil {
			return nil, ErrSystem(err)
		}
	}
	u := buildUpload(userID, row)
	if err := store.PrepareUpload(ctx, u); err != nil {
		return nil, ErrSystem(err)
	}
	uploadCache.Set(row.ID, &file.ChunkedUpload{FileUpload: row})
	return toUploadInfo(row, u), nil
}

// TakeUpload 取走 userID 一个传完的暂存文件：挪进 dir（放进一个新建的子目录，同名的不冲突），上传记录删掉。
// 返回挪过去的路径。max 是这个用途允许的大小。
func (f *FileUsecase) TakeUpload(ctx context.Context, userID, uploadID, dir string, max int64) (string, error) {
	row, err := f.repo.QueryByUserID(ctx, userID, uploadID)
	if err != nil || !row.Completed {
		return "", response.BadRequest("文件还没传完")
	}
	if int64(row.FileSize) > max {
		return "", response.BadRequest("文件 " + row.FileName + " 太大了")
	}
	staged := filepath.Join(row.Path, row.FileName)
	if rel, err := filepath.Rel(stagingDir(userID), staged); err != nil || filepath.IsAbs(rel) || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) || !agentfs.IsFile(staged) {
		return "", response.BadRequest("文件 " + row.FileName + " 不在了，重新传一次")
	}
	full, err := agentfs.Adopt(dir, staged)
	if err != nil {
		return "", response.BadRequest("保存文件 " + row.FileName + " 失败：" + err.Error())
	}
	_ = os.Remove(row.Path)
	if err := f.repo.DeleteUploadCascade(ctx, row.ID); err != nil {
		return "", ErrSystem(err)
	}
	return full, nil
}

// sweepStaging 清掉暂存目录里放了很久没取走的文件（传了又没用上的）。
func sweepStaging(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-stagingTTL)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			agentfs.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// PutUploadPart 收下 userID 自己的上传会话的一个分片。
func (f *FileUsecase) PutUploadPart(ctx context.Context, userID, uploadID string, part uint64, body io.Reader) error {
	info, err := f.getChunkedUpload(ctx, uploadID, userID)
	if err != nil {
		return err
	}
	size, hash, err := info.UploadFilePart(body, part)
	if err != nil {
		return err
	}
	if err = f.repo.SaveChunkRecord(ctx, uploadID, part, hash, size); err != nil {
		return ErrSystem(err)
	}
	return nil
}

// ServeUploadPart PUT /api/v1/uploads/{上传}/{分片}：登录的人传自己的分片。
func (f *FileUsecase) ServeUploadPart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	who, ok := auth.FromContext(r.Context())
	if !ok {
		response.WriteError(w, r, ErrTokenInvalid)
		return
	}
	uploadID, rawPart, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, UploadPrefix), "/")
	part, err := strconv.ParseUint(rawPart, 10, 64)
	if uploadID == "" || err != nil {
		response.WriteError(w, r, ErrUploadPartInvalid)
		return
	}
	if err := f.PutUploadPart(r.Context(), who.UserID, uploadID, part, r.Body); err != nil {
		response.WriteError(w, r, err)
		return
	}
	response.Write(w, r, []byte("ok"))
}

// ---- 文件来源（本机目录 / OSS / FTP / WebDAV，全局/管理员维护）----

func validSourceType(typ string) bool {
	return typ == "local" || typ == "oss" || typ == "ftp" || typ == "webdav"
}

// parseStoredConfig 解析数据库中存储的配置 JSON（密钥字段仍为加密态）。
func (f *FileUsecase) parseStoredConfig(rec *gen.FileSource) (file.Config, error) {
	var cfg file.Config
	if rec.Config != "" {
		if err := json.Unmarshal([]byte(rec.Config), &cfg); err != nil {
			return cfg, err
		}
	}
	cfg.Type = string(rec.Type)
	return cfg, nil
}

// decryptedConfig 解析并解密密钥，得到可用于构造 Store 的明文配置。
func (f *FileUsecase) decryptedConfig(rec *gen.FileSource) (file.Config, error) {
	cfg, err := f.parseStoredConfig(rec)
	if err != nil {
		return cfg, err
	}
	if cfg.SecretKey != "" {
		if v, err := f.box.Decrypt(cfg.SecretKey); err == nil {
			cfg.SecretKey = v
		}
	}
	if cfg.Password != "" {
		if v, err := f.box.Decrypt(cfg.Password); err == nil {
			cfg.Password = v
		}
	}
	return cfg, nil
}

// publicBaseOf 测试未保存的来源时用的公开访问地址：规整失败时按没填。
func publicBaseOf(raw string) string {
	s, _ := httpBaseURL(raw)
	return s
}

// maxCacheMaxAge 对象存储来源缓存时长的上限（一年）。
const maxCacheMaxAge = 365 * 24 * 3600

// checkOSSConfig 规整并校验对象存储来源独有的公开访问地址、缓存时长与分片大小（就地写回请求）；其他类型的来源不用这几项。
func checkOSSConfig(typ string, c *v1.FileSourceConfig) error {
	if c == nil {
		return nil
	}
	if typ != "oss" {
		c.PublicUrl = ""
		c.CacheMaxAge = 0
		c.PartSizeMb = 0
		return nil
	}
	s, ok := httpBaseURL(c.PublicUrl)
	if !ok {
		return ErrFileSourcePublicURL
	}
	c.PublicUrl = s
	if c.CacheMaxAge < 0 || c.CacheMaxAge > maxCacheMaxAge {
		return ErrFileSourceCacheMaxAge
	}
	if c.PartSizeMb != 0 && (c.PartSizeMb < file.MinOSSPartSizeMB || c.PartSizeMb > file.MaxOSSPartSizeMB) {
		return ErrFileSourcePartSize
	}
	return nil
}

// buildStoredConfig 由请求配置生成入库 JSON（密钥加密）；existing 提供「更新时密钥留空=保留原值」的回退。
func (f *FileUsecase) buildStoredConfig(typ string, c *v1.FileSourceConfig, existing *file.Config) (string, error) {
	if c == nil {
		c = &v1.FileSourceConfig{}
	}
	cfg := file.Config{
		Type:        typ,
		Endpoint:    c.GetEndpoint(),
		Region:      c.GetRegion(),
		Bucket:      c.GetBucket(),
		AccessKey:   c.GetAccessKey(),
		Prefix:      c.GetPrefix(),
		UseSSL:      c.GetUseSsl(),
		PathStyle:   c.GetPathStyle(),
		PublicURL:   c.GetPublicUrl(),
		CacheMaxAge: c.GetCacheMaxAge(),
		PartSizeMB:  c.GetPartSizeMb(),
		Host:        c.GetHost(),
		Port:        int(c.GetPort()),
		Username:    c.GetUsername(),
		BasePath:    c.GetBasePath(),
		TLS:         c.GetTls(),
		URL:         c.GetUrl(),
	}
	if c.GetSecretKey() != "" {
		enc, err := f.box.Encrypt(c.GetSecretKey())
		if err != nil {
			return "", err
		}
		cfg.SecretKey = enc
	} else if existing != nil {
		cfg.SecretKey = existing.SecretKey // 已是加密态
	}
	if c.GetPassword() != "" {
		enc, err := f.box.Encrypt(c.GetPassword())
		if err != nil {
			return "", err
		}
		cfg.Password = enc
	} else if existing != nil {
		cfg.Password = existing.Password
	}
	b, err := json.Marshal(cfg)
	return string(b), err
}

// requestToConfig 直接用请求里的明文配置（测试未保存来源时使用）。
func requestToConfig(typ string, c *v1.FileSourceConfig) file.Config {
	if c == nil {
		c = &v1.FileSourceConfig{}
	}
	return file.Config{
		Type:        typ,
		Endpoint:    c.GetEndpoint(),
		Region:      c.GetRegion(),
		Bucket:      c.GetBucket(),
		AccessKey:   c.GetAccessKey(),
		SecretKey:   c.GetSecretKey(),
		Prefix:      c.GetPrefix(),
		UseSSL:      c.GetUseSsl(),
		PathStyle:   c.GetPathStyle(),
		PublicURL:   publicBaseOf(c.GetPublicUrl()),
		CacheMaxAge: c.GetCacheMaxAge(),
		PartSizeMB:  c.GetPartSizeMb(),
		Host:        c.GetHost(),
		Port:        int(c.GetPort()),
		Username:    c.GetUsername(),
		Password:    c.GetPassword(),
		BasePath:    c.GetBasePath(),
		TLS:         c.GetTls(),
		URL:         c.GetUrl(),
	}
}

// toFileSourceInfo 映射为对外信息：密钥脱敏（清空），附带能力。
func (f *FileUsecase) toFileSourceInfo(rec *gen.FileSource) *v1.FileSourceInfo {
	cfg, _ := f.parseStoredConfig(rec)
	caps := file.CapsForType(string(rec.Type))
	creator := ""
	if rec.Edges.User != nil {
		creator = rec.Edges.User.Name
		if creator == "" {
			creator = rec.Edges.User.Username
		}
	}
	return &v1.FileSourceInfo{
		Id:           rec.ID,
		Name:         rec.Name,
		Type:         string(rec.Type),
		Enabled:      rec.Enabled,
		Redirect_302: rec.Redirect302,
		Config: &v1.FileSourceConfig{
			Endpoint:    cfg.Endpoint,
			Region:      cfg.Region,
			Bucket:      cfg.Bucket,
			AccessKey:   cfg.AccessKey,
			Prefix:      cfg.Prefix,
			UseSsl:      cfg.UseSSL,
			PathStyle:   cfg.PathStyle,
			PublicUrl:   cfg.PublicURL,
			CacheMaxAge: cfg.CacheMaxAge,
			PartSizeMb:  cfg.PartSizeMB,
			Host:        cfg.Host,
			Port:        int32(cfg.Port),
			Username:    cfg.Username,
			BasePath:    cfg.BasePath,
			Tls:         cfg.TLS,
			Url:         cfg.URL,
			// SecretKey / Password 不返回
		},
		Caps: &v1.FileSourceCaps{
			Presign:         caps.Presign,
			Copy:            caps.Copy,
			Move:            caps.Move,
			Compress:        caps.Compress,
			ResumableUpload: caps.ResumableUpload,
		},
		CreatorName: creator,
		CreateTime:  timestamppb.New(rec.CreateTime),
		UpdateTime:  timestamppb.New(rec.UpdateTime),
		LastTest:    lastTestOf(rec),
	}
}

// lastTestOf 取出来源最近一次测试结果，未测试过返回 nil。
func lastTestOf(rec *gen.FileSource) *v1.FileSourceTestResult {
	if rec.LastTestTime == nil {
		return nil
	}
	return &v1.FileSourceTestResult{
		Ok:         rec.LastTestOk,
		LatencyMs:  rec.LastTestLatencyMs,
		Message:    rec.LastTestMessage,
		TestedAt:   timestamppb.New(*rec.LastTestTime),
		UsedBytes:  rec.LastTestUsedBytes,
		TotalBytes: rec.LastTestTotalBytes,
	}
}

func (f *FileUsecase) ListFileSources(ctx context.Context, req *v1.ListFileSourcesRequest) (*v1.ListFileSourcesResponse, error) {
	items, err := f.repo.ListFileSources(ctx, req.GetKeywords(), "", req.GetEnabledOnly())
	if err != nil {
		return nil, ErrSystem(err)
	}
	total, free := file.LocalDiskUsage("")
	resp := &v1.ListFileSourcesResponse{
		Items:          make([]*v1.FileSourceInfo, 0, len(items)),
		LocalDiskTotal: total,
		LocalDiskFree:  free,
	}
	for _, it := range items {
		resp.Items = append(resp.Items, f.toFileSourceInfo(it))
	}
	return resp, nil
}

// checkLocalSource 校验本机目录来源的根目录（绝对路径、已存在的文件夹）；其它类型不校验。
func checkLocalSource(typ string, c *v1.FileSourceConfig) error {
	if typ != "local" {
		return nil
	}
	if _, err := file.NewStore(requestToConfig(typ, c)); err != nil {
		return ErrSystem(err)
	}
	return nil
}

func (f *FileUsecase) CreateFileSource(ctx context.Context, userID string, req *v1.CreateFileSourceRequest) (*v1.FileSourceInfo, error) {
	if !validSourceType(req.Type) {
		return nil, ErrFileSourceType
	}
	if err := checkLocalSource(req.Type, req.Config); err != nil {
		return nil, err
	}
	if err := checkOSSConfig(req.Type, req.Config); err != nil {
		return nil, err
	}
	cfgJSON, err := f.buildStoredConfig(req.Type, req.Config, nil)
	if err != nil {
		return nil, ErrSystem(err)
	}
	// 302 直链仅对支持预签名的来源（对象存储）有意义。
	redirect := req.Redirect_302 && file.CapsForType(req.Type).Presign
	rec, err := f.repo.CreateFileSource(ctx, userID, req.Name, req.Type, cfgJSON, req.Enabled, redirect)
	if err != nil {
		return nil, ErrSystem(err)
	}
	if full, err := f.repo.GetFileSource(ctx, rec.ID); err == nil {
		rec = full
	}
	return f.toFileSourceInfo(rec), nil
}

func (f *FileUsecase) UpdateFileSource(ctx context.Context, req *v1.UpdateFileSourceRequest) (*v1.FileSourceInfo, error) {
	rec, err := f.repo.GetFileSource(ctx, req.Id)
	if err != nil {
		return nil, ErrFileSourceNotFound
	}
	if err := checkLocalSource(string(rec.Type), req.Config); err != nil {
		return nil, err
	}
	if err := checkOSSConfig(string(rec.Type), req.Config); err != nil {
		return nil, err
	}
	existing, _ := f.parseStoredConfig(rec)
	cfgJSON, err := f.buildStoredConfig(string(rec.Type), req.Config, &existing)
	if err != nil {
		return nil, ErrSystem(err)
	}
	redirect := req.Redirect_302 && file.CapsForType(string(rec.Type)).Presign
	if _, err := f.repo.UpdateFileSource(ctx, req.Id, req.Name, cfgJSON, req.Enabled, redirect); err != nil {
		return nil, ErrSystem(err)
	}
	full, err := f.repo.GetFileSource(ctx, req.Id)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return f.toFileSourceInfo(full), nil
}

func (f *FileUsecase) DeleteFileSource(ctx context.Context, id string) error {
	if err := f.repo.DeleteFileSource(ctx, id); err != nil {
		return ErrSystem(err)
	}
	return nil
}

// sourceUsageTimeout 是测试时查询来源容量的超时（不影响连通性结论）。
const sourceUsageTimeout = 5 * time.Second

// TestFileSource 测试来源连通性：传 id 测已存在来源（结果回写为「最近一次测试」）；否则用请求里的明文配置测未保存的来源。
// 连通后顺带查询来源容量（本机目录=所在磁盘、WebDAV=RFC 4331 配额；其它来源未知）。
func (f *FileUsecase) TestFileSource(ctx context.Context, req *v1.TestFileSourceRequest) (*v1.TestFileSourceResponse, error) {
	var cfg file.Config
	if req.Id != "" {
		rec, err := f.repo.GetFileSource(ctx, req.Id)
		if err != nil {
			return &v1.TestFileSourceResponse{Result: &v1.FileSourceTestResult{Message: "来源不存在", TestedAt: timestamppb.Now()}}, nil
		}
		cfg, err = f.decryptedConfig(rec)
		if err != nil {
			return f.finishSourceTest(ctx, req.Id, &v1.FileSourceTestResult{Message: err.Error()}), nil
		}
	} else {
		if !validSourceType(req.Type) {
			return &v1.TestFileSourceResponse{Result: &v1.FileSourceTestResult{Message: "类型不合法", TestedAt: timestamppb.Now()}}, nil
		}
		cfg = requestToConfig(req.Type, req.Config)
	}
	start := time.Now()
	store, err := file.NewStore(cfg)
	if err != nil {
		return f.finishSourceTest(ctx, req.Id, &v1.FileSourceTestResult{LatencyMs: time.Since(start).Milliseconds(), Message: err.Error()}), nil
	}
	if _, err := store.List(ctx, "", v1.FileSortField_FILE_SORT_FIELD_NAME, false); err != nil {
		return f.finishSourceTest(ctx, req.Id, &v1.FileSourceTestResult{LatencyMs: time.Since(start).Milliseconds(), Message: err.Error()}), nil
	}
	res := &v1.FileSourceTestResult{Ok: true, LatencyMs: time.Since(start).Milliseconds(), Message: "连接成功"}
	if ur, ok := store.(file.UsageReporter); ok {
		uctx, cancel := context.WithTimeout(ctx, sourceUsageTimeout)
		if used, total, err := ur.Usage(uctx); err == nil {
			res.UsedBytes, res.TotalBytes = used, total
		}
		cancel()
	}
	return f.finishSourceTest(ctx, req.Id, res), nil
}

// finishSourceTest 补全测试结果（耗时下限 1ms、测试时间）；已保存来源同时回写最近一次测试记录（回写失败不影响本次结果）。
func (f *FileUsecase) finishSourceTest(ctx context.Context, id string, res *v1.FileSourceTestResult) *v1.TestFileSourceResponse {
	if res.LatencyMs < 1 {
		res.LatencyMs = 1
	}
	res.TestedAt = timestamppb.Now()
	if id != "" {
		_ = f.repo.SaveFileSourceTest(ctx, id, res)
	}
	return &v1.TestFileSourceResponse{Result: res}
}

// ---- 分享 ----
// biz 仅做鉴权 + 仓储编排；令牌生成、提取码/有效期校验、目录浏览与打包下载等逻辑在 pkg/share。

// ---- 分享 ----

const (
	shareCleanupTaskType = "share.cleanup"
	shareCleanupInterval = 6 * time.Hour
)

// shareCleanupTask 定时删除过期满 shareExpiredRetention 的分享（连同下载记录）。
type shareCleanupTask struct {
	repo FileRepo
}

func (t *shareCleanupTask) Meta() task.Meta {
	return task.Meta{
		ID:       shareCleanupTaskType,
		Type:     shareCleanupTaskType,
		Kind:     task.KindScheduled,
		Resume:   task.ResumeAlways,
		Interval: shareCleanupInterval,
		Title:    "过期分享清理",
	}
}

func (t *shareCleanupTask) Payload() any { return nil }

func (t *shareCleanupTask) Run(ctx context.Context, _ task.Reporter) error {
	_, err := t.repo.DeleteSharesExpiredBefore(ctx, time.Now().Add(-shareExpiredRetention))
	return err
}

func newShareToken() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func shareKindOf(rec *gen.FileShare) v1.ShareKind {
	if rec.Kind == fileshare.KindFolder {
		return v1.ShareKind_SHARE_KIND_FOLDER
	}
	return v1.ShareKind_SHARE_KIND_FILE
}

func shareKindFilter(k v1.ShareKind) string {
	switch k {
	case v1.ShareKind_SHARE_KIND_FILE:
		return string(fileshare.KindFile)
	case v1.ShareKind_SHARE_KIND_FOLDER:
		return string(fileshare.KindFolder)
	}
	return ""
}

func toShare(rec *gen.FileShare) *v1.Share {
	out := &v1.Share{
		Id:            rec.ID,
		Kind:          shareKindOf(rec),
		Name:          rec.Name,
		SourceId:      rec.SourceID,
		Path:          rec.Path,
		Size:          rec.Size,
		FileCount:     rec.FileCount,
		Token:         rec.Token,
		Code:          rec.Code,
		Direct:        rec.Direct,
		MaxDownloads:  rec.MaxDownloads,
		DownloadCount: rec.DownloadCount,
		Enabled:       rec.Enabled,
		CreateTime:    timestamppb.New(rec.CreateTime),
		UpdateTime:    timestamppb.New(rec.UpdateTime),
	}
	if rec.ExpiresAt != nil {
		out.ExpiresAt = timestamppb.New(*rec.ExpiresAt)
	}
	return out
}

func shareAvailable(rec *gen.FileShare, now time.Time) bool {
	if !rec.Enabled {
		return false
	}
	if rec.ExpiresAt != nil && now.After(*rec.ExpiresAt) {
		return false
	}
	return rec.MaxDownloads <= 0 || rec.DownloadCount < rec.MaxDownloads
}

// CreateShare 分享一个文件或文件夹：文件夹在创建时数一次文件数与总大小。
func (f *FileUsecase) CreateShare(ctx context.Context, userID string, req *v1.CreateShareRequest) (*v1.Share, error) {
	if req.Direct && req.Code != "" {
		return nil, ErrShareDirectWithCode
	}
	store, _, err := f.storeFor(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	entry, err := store.Stat(ctx, req.Path)
	if err != nil {
		return nil, ErrFileNotExist
	}
	rec := ShareRecord{
		UserID:       userID,
		Kind:         string(fileshare.KindFile),
		SourceID:     req.SourceId,
		Path:         req.Path,
		Name:         strings.TrimSpace(req.Name),
		Size:         entry.Size,
		FileCount:    1,
		Code:         req.Code,
		Direct:       req.Direct,
		MaxDownloads: req.MaxDownloads,
		Enabled:      req.Enabled,
	}
	if rec.Name == "" {
		rec.Name = entry.Name
	}
	if entry.IsDir {
		rec.Kind = string(fileshare.KindFolder)
		cctx, cancel := context.WithTimeout(ctx, shareCountTimeout)
		files, size, err := file.Count(cctx, store, req.Path, shareCountLimit)
		cancel()
		rec.FileCount, rec.Size = files, size
		if err != nil {
			rec.FileCount, rec.Size = -1, 0
		}
	}
	if req.ExpiresAt != nil {
		t := req.ExpiresAt.AsTime()
		rec.ExpiresAt = &t
	}
	if rec.Token, err = newShareToken(); err != nil {
		return nil, ErrSystem(err)
	}
	created, err := f.repo.CreateShare(ctx, rec)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return toShare(created), nil
}

// ListShares 我的分享。
func (f *FileUsecase) ListShares(ctx context.Context, userID string, req *v1.ListSharesRequest) (*v1.ListSharesResponse, error) {
	items, total, err := f.repo.ListShares(ctx, userID, req.Page, req.PageSize, req.GetKeywords(), req.GetStatus(), shareKindFilter(req.Kind))
	if err != nil {
		return nil, ErrSystem(err)
	}
	stats, err := f.repo.ShareStats(ctx, userID)
	if err != nil {
		return nil, ErrSystem(err)
	}
	resp := &v1.ListSharesResponse{
		Page:     req.Page,
		PageSize: req.PageSize,
		Total:    total,
		Stats:    stats,
		Items:    make([]*v1.Share, 0, len(items)),
	}
	for _, it := range items {
		resp.Items = append(resp.Items, toShare(it))
	}
	return resp, nil
}

// UpdateShare 修改分享的设置（含启停、续期；过期的分享也能改了重新开）。
func (f *FileUsecase) UpdateShare(ctx context.Context, userID string, req *v1.UpdateShareRequest) (*v1.Share, error) {
	if req.Direct && req.Code != "" {
		return nil, ErrShareDirectWithCode
	}
	cur, err := f.repo.GetShare(ctx, userID, req.Id)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, ErrShareNotFound
		}
		return nil, ErrSystem(err)
	}
	set := ShareSettings{
		Name:         strings.TrimSpace(req.Name),
		Code:         req.Code,
		Direct:       req.Direct,
		MaxDownloads: req.MaxDownloads,
		Enabled:      req.Enabled,
	}
	if set.Name == "" {
		set.Name = cur.Name
	}
	if req.ExpiresAt != nil {
		t := req.ExpiresAt.AsTime()
		set.ExpiresAt = &t
	}
	rec, err := f.repo.UpdateShare(ctx, userID, req.Id, set)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, ErrShareNotFound
		}
		return nil, ErrSystem(err)
	}
	return toShare(rec), nil
}

// DeleteShare 删除分享。
func (f *FileUsecase) DeleteShare(ctx context.Context, userID, id string) error {
	if err := f.repo.DeleteShare(ctx, userID, id); err != nil {
		return ErrSystem(err)
	}
	return nil
}

// sourceRedirects 来源开了 302 且能预签名：下载由来源直接下发。
func (f *FileUsecase) sourceRedirects(ctx context.Context, sourceID string) bool {
	store, src, err := f.storeFor(ctx, sourceID)
	if err != nil || src == nil || !src.Redirect302 {
		return false
	}
	_, ok := store.(file.Presigner)
	return ok
}

// GetShareMeta 分享页：分享的基本信息（不含提取码与真实路径）。
func (f *FileUsecase) GetShareMeta(ctx context.Context, token string) (*v1.ShareMeta, error) {
	rec, err := f.repo.GetShareByToken(ctx, token)
	if err != nil {
		return nil, ErrShareNotFound
	}
	meta := &v1.ShareMeta{
		Kind:           shareKindOf(rec),
		Name:           rec.Name,
		NeedCode:       rec.Code != "",
		CodeLength:     int32(len([]rune(rec.Code))),
		MaxDownloads:   rec.MaxDownloads,
		DownloadCount:  rec.DownloadCount,
		Available:      shareAvailable(rec, time.Now()),
		Size:           rec.Size,
		FileCount:      rec.FileCount,
		CreateTime:     timestamppb.New(rec.CreateTime),
		SourceRedirect: f.sourceRedirects(ctx, rec.SourceID),
		Direct:         rec.Direct,
	}
	if rec.ExpiresAt != nil {
		meta.ExpiresAt = timestamppb.New(*rec.ExpiresAt)
	}
	if owner := rec.Edges.User; owner != nil {
		meta.OwnerName = owner.Name
		meta.OwnerAvatar = owner.Avatar
	}
	if until, locked := shareCodeLockedUntil(shareAttemptKey(ctx, token)); locked {
		meta.LockedUntil = timestamppb.New(until)
	}
	return meta, nil
}

// 提取码防爆破：同一访客（IP）对同一分享连续输错 shareCodeMaxFails 次后锁定 shareCodeLockTTL。
const (
	shareCodeMaxFails = 5
	shareCodeLockTTL  = 10 * time.Minute
)

type shareCodeAttempt struct {
	fails       int
	last        time.Time
	lockedUntil time.Time
}

var (
	shareCodeAttempts   = cache.New[string, *shareCodeAttempt](30 * time.Minute)
	shareCodeAttemptsMu sync.Mutex
)

func shareAttemptKey(ctx context.Context, token string) string {
	return token + "|" + utils.ClientIPFromContext(ctx)
}

// shareCodeLockedUntil 返回该访客是否处于锁定期及解锁时间。
func shareCodeLockedUntil(key string) (time.Time, bool) {
	shareCodeAttemptsMu.Lock()
	defer shareCodeAttemptsMu.Unlock()
	a, ok := shareCodeAttempts.Get(key)
	if !ok || a == nil || !time.Now().Before(a.lockedUntil) {
		return time.Time{}, false
	}
	return a.lockedUntil, true
}

// recordShareCodeFail 记一次提取码错误，返回剩余可尝试次数与（达到上限时的）解锁时间。
func recordShareCodeFail(key string) (int, time.Time) {
	shareCodeAttemptsMu.Lock()
	defer shareCodeAttemptsMu.Unlock()
	now := time.Now()
	a, ok := shareCodeAttempts.Get(key)
	if !ok || a == nil || now.Sub(a.last) > shareCodeLockTTL {
		a = &shareCodeAttempt{}
	}
	a.fails++
	a.last = now
	if a.fails >= shareCodeMaxFails {
		a.fails = 0
		a.lockedUntil = now.Add(shareCodeLockTTL)
		shareCodeAttempts.Set(key, a)
		return 0, a.lockedUntil
	}
	shareCodeAttempts.Set(key, a)
	return shareCodeMaxFails - a.fails, time.Time{}
}

// CreateShareSession 分享页：凭提取码（没有提取码的直接）换一个访问会话；限时分享下会话不晚于分享过期。
func (f *FileUsecase) CreateShareSession(ctx context.Context, token, code string) (*v1.ShareSession, error) {
	rec, err := f.repo.GetShareByToken(ctx, token)
	if err != nil {
		return nil, ErrShareNotFound
	}
	now := time.Now()
	switch {
	case !rec.Enabled:
		return &v1.ShareSession{Message: "分享已关闭"}, nil
	case rec.ExpiresAt != nil && now.After(*rec.ExpiresAt):
		return &v1.ShareSession{Message: "分享已过期"}, nil
	case rec.MaxDownloads > 0 && rec.DownloadCount >= rec.MaxDownloads:
		return &v1.ShareSession{Message: "分享下载次数已用尽"}, nil
	}
	if rec.Code != "" {
		key := shareAttemptKey(ctx, token)
		if until, locked := shareCodeLockedUntil(key); locked {
			return &v1.ShareSession{
				NeedCode:    true,
				Message:     "提取码错误次数过多，请稍后再试",
				LockedUntil: timestamppb.New(until),
			}, nil
		}
		if rec.Code != code {
			resp := &v1.ShareSession{NeedCode: true}
			if code != "" {
				left, until := recordShareCodeFail(key)
				resp.Message = "提取码错误"
				resp.AttemptsLeft = int64(left)
				if !until.IsZero() {
					resp.Message = "提取码错误次数过多，请稍后再试"
					resp.LockedUntil = timestamppb.New(until)
				}
			}
			return resp, nil
		}
		shareCodeAttempts.Del(key)
	}
	until := now.Add(ShareSessionTTL)
	if rec.ExpiresAt != nil && rec.ExpiresAt.Before(until) {
		until = *rec.ExpiresAt
	}
	session, err := f.shareSessions.IssueUntil("", rec.ID, until)
	if err != nil {
		return nil, ErrSystem(err)
	}
	return &v1.ShareSession{
		Session:   session,
		ExpiresAt: timestamppb.New(until),
	}, nil
}

func (f *FileUsecase) shareSessionValid(session string, rec *gen.FileShare) bool {
	if session == "" {
		return false
	}
	_, shareID, ok := f.shareSessions.Get(session)
	return ok && shareID == rec.ID
}

// cleanSharePath 访问者给的相对路径规整成没有 .. 的正斜杠相对路径。
func cleanSharePath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	return strings.TrimPrefix(path.Clean("/"+strings.Trim(p, "/")), "/")
}

// joinSharePath 分享根下相对路径对应的来源路径。
func joinSharePath(root, rel string) string {
	if rel == "" {
		return root
	}
	return strings.TrimRight(root, "/\\") + "/" + rel
}

// ListShareDir 分享页：浏览文件夹分享里的一层（要有效的访问会话）。
func (f *FileUsecase) ListShareDir(ctx context.Context, req *v1.ListShareDirRequest) (*v1.ListShareDirResponse, error) {
	rec, err := f.repo.GetShareByToken(ctx, req.Token)
	if err != nil || rec.Kind != fileshare.KindFolder {
		return nil, ErrShareNotFound
	}
	if !shareAvailable(rec, time.Now()) {
		return nil, ErrShareUnavailable
	}
	if !f.shareSessionValid(req.Session, rec) {
		return nil, ErrShareSessionInvalid
	}
	store, _, err := f.storeFor(ctx, rec.SourceID)
	if err != nil {
		return nil, err
	}
	sub := cleanSharePath(req.SubPath)
	entries, err := store.List(ctx, joinSharePath(rec.Path, sub), file.SortByName, false)
	if err != nil {
		return nil, ErrFileNotExist
	}
	file.FillChildCounts(ctx, store, entries)
	items := make([]*v1.ShareEntry, 0, len(entries))
	for _, e := range entries {
		rel := e.Name
		if sub != "" {
			rel = sub + "/" + e.Name
		}
		items = append(items, &v1.ShareEntry{
			Name:       e.Name,
			IsDir:      e.IsDir,
			Size:       e.Size,
			UpdateTime: e.UpdateTime,
			RelPath:    rel,
			ChildCount: e.ChildCount,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return items[i].Name < items[j].Name
	})
	return &v1.ListShareDirResponse{Items: items, SubPath: sub}, nil
}

type shareAccess struct {
	rec  *gen.FileShare
	rest string
}

type shareKey struct{}

// IdentifyShare 认分享下载地址 /s/{令牌}/{路径}：分享可用，并且开了直链或带着有效的访问会话（?session=）。
func (f *FileUsecase) IdentifyShare(ctx context.Context, r *http.Request) (context.Context, error) {
	token, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, SharePrefix), "/")
	rec, err := f.repo.GetShareByToken(ctx, token)
	if err != nil {
		return nil, ErrShareNotFound
	}
	if !shareAvailable(rec, time.Now()) {
		return nil, ErrShareUnavailable
	}
	if !(rec.Direct && rec.Code == "") && !f.shareSessionValid(r.URL.Query().Get("session"), rec) {
		return nil, ErrShareSessionInvalid
	}
	return context.WithValue(ctx, shareKey{}, shareAccess{rec: rec, rest: rest}), nil
}

// ServeShare 送出分享里的内容：文件分享送文件；文件夹分享在根上打包整个文件夹（或 ?path= 选中的几项），
// 其下的路径送那个文件（是目录时打包）。整份下载（不含预览与 Range 续传）计一次下载次数。
func (f *FileUsecase) ServeShare(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	acc, ok := ctx.Value(shareKey{}).(shareAccess)
	if !ok {
		response.WriteError(w, r, ErrShareSessionInvalid)
		return
	}
	rec := acc.rec
	store, src, err := f.storeFor(ctx, rec.SourceID)
	if err != nil {
		response.WriteError(w, r, err)
		return
	}
	q := r.URL.Query()
	inline := q.Get("inline") == "1"
	countable := r.Header.Get("Range") == "" && !inline
	record := func(redirected bool) {
		if countable {
			_ = f.repo.RecordShareDownload(ctx, rec.ID, rec.UserID, redirected)
		}
	}
	target := rec.Path
	if rec.Kind == fileshare.KindFolder {
		sub := cleanSharePath(acc.rest)
		if sub == "" {
			roots := []string{rec.Path}
			if picks := q["path"]; len(picks) > 0 {
				roots = roots[:0]
				seen := make(map[string]bool, len(picks))
				for _, p := range picks {
					if c := cleanSharePath(p); c != "" && !seen[c] {
						seen[c] = true
						roots = append(roots, joinSharePath(rec.Path, c))
					}
				}
			}
			if len(roots) == 0 {
				response.WriteError(w, r, ErrFileNotExist)
				return
			}
			if file.ZipTo(ctx, store, roots, rec.Name, w) == nil {
				record(false)
			}
			return
		}
		target = joinSharePath(rec.Path, sub)
	}
	entry, err := store.Stat(ctx, target)
	if err != nil {
		response.WriteError(w, r, ErrFileNotExist)
		return
	}
	if entry.IsDir {
		if file.ZipTo(ctx, store, []string{target}, entry.Name, w) == nil {
			record(false)
		}
		return
	}
	if src != nil && src.Redirect302 {
		if presigner, ok := store.(file.Presigner); ok {
			if u, err := presigner.Presign(ctx, target, inline, fileServeTTL); err == nil {
				http.Redirect(w, r, u, http.StatusFound)
				record(true)
				return
			}
		}
	}
	if err := file.ServeEntry(ctx, store, target, inline, w, r); err != nil {
		response.WriteError(w, r, ErrFileNotExist)
		return
	}
	record(false)
}

// toUploadInfo 由数据库行 + 上传会话载体构造上传信息：part_urls 为各分片在 momoko 上的上传地址。
func toUploadInfo(row *gen.FileUpload, u *file.Upload) *v1.UploadInfo {
	info := &v1.UploadInfo{
		UploadId:      row.ID,
		PartSize:      row.ChunkSize,
		FileSize:      row.FileSize,
		TotalParts:    row.TotalChunks,
		UploadedParts: u.Uploaded,
		Completed:     row.Completed,
		Cancel:        row.Cancel,
		ExpiredAt:     timestamppb.New(row.CreateTime.Add(UploadPeriod)),
		PartUrls:      u.PartURLs,
	}
	if info.UploadedParts == nil {
		info.UploadedParts = make(map[uint64]string)
	}
	return info
}
