package service

import (
	"context"
	stdhttp "net/http"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/pkg/access"
	"momoko/pkg/auth"
)

type FileService struct {
	v1.UnimplementedFileManagerServer

	uc        *biz.FileUsecase
	downloads *biz.Downloads
}

// Routes 原始 HTTP 路由与它们的鉴权：下载凭登记过的凭证，分片上传要登录（只能传自己的上传会话），
// 分享下载凭分享（开了直链，或带着分享页换来的访问会话）。
func (f *FileService) Routes() []access.Route {
	return []access.Route{
		{Path: biz.DownloadPrefix, Prefix: true, Rule: access.ForTicket(f.downloads.Identify), Handler: stdhttp.HandlerFunc(f.uc.ServeDownload)},
		{Path: biz.UploadPrefix, Prefix: true, Rule: access.ForLogin(), Handler: stdhttp.HandlerFunc(f.uc.ServeUploadPart)},
		{Path: biz.SharePrefix, Prefix: true, Rule: access.ForTicket(f.uc.IdentifyShare), Handler: stdhttp.HandlerFunc(f.uc.ServeShare)},
	}
}

func NewFileService(uc *biz.FileUsecase, downloads *biz.Downloads) *FileService {
	return &FileService{uc: uc, downloads: downloads}
}

func (f *FileService) GetFileSystemList(ctx context.Context, req *v1.GetFileSystemListRequest) (*v1.GetFileSystemListResponse, error) {
	return f.uc.GetFileSystemList(ctx, req)
}

func (f *FileService) GetFileSystemTree(ctx context.Context, req *v1.GetFileSystemTreeRequest) (*v1.GetFileSystemTreeResponse, error) {
	return f.uc.GetFileSystemTree(ctx, req)
}

func (f *FileService) BatchDeleteFileSystem(ctx context.Context, req *v1.BatchDeleteFileSystemRequest) (*v1.BatchDeleteFileSystemResponse, error) {
	return f.uc.BatchDeleteFileSystem(ctx, req)
}

func (f *FileService) BatchCompressFileSystem(ctx context.Context, req *v1.BatchCompressFileSystemRequest) (*v1.BatchCompressFileSystemResponse, error) {
	return f.uc.BatchCompressFileSystem(ctx, req)
}

func (f *FileService) UnzipFileSystem(ctx context.Context, req *v1.UnzipFileSystemRequest) (*v1.UnzipFileSystemResponse, error) {
	return f.uc.UnzipFileSystem(ctx, req)
}

func (f *FileService) CreateFileSystem(ctx context.Context, req *v1.CreateFileSystemRequest) (*v1.CreateFileSystemResponse, error) {
	return f.uc.CreateFileSystem(ctx, req)
}

func (f *FileService) RenameFileSystem(ctx context.Context, req *v1.RenameFileSystemRequest) (*v1.RenameFileSystemResponse, error) {
	return f.uc.RenameFileSystem(ctx, req)
}

func (f *FileService) CopyFileSystem(ctx context.Context, req *v1.CopyFileSystemRequest) (*v1.CopyFileSystemResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return f.uc.CopyFileSystem(ctx, authCtx.UserID, req)
}

func (f *FileService) CutFileSystem(ctx context.Context, req *v1.CutFileSystemRequest) (*v1.CutFileSystemResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return f.uc.CutFileSystem(ctx, authCtx.UserID, req)
}

func (f *FileService) GetFileTask(ctx context.Context, req *v1.GetFileTaskRequest) (*v1.GetFileTaskResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	task, err := f.uc.GetFileTask(ctx, authCtx.UserID, req.TaskId)
	if err != nil {
		return nil, err
	}
	return &v1.GetFileTaskResponse{Task: task}, nil
}

func (f *FileService) EditFileSystemFile(ctx context.Context, req *v1.EditFileSystemFileRequest) (*v1.EditFileSystemFileResponse, error) {
	return f.uc.EditFileSystemFile(ctx, req)
}

func (f *FileService) CreateFileDownload(ctx context.Context, req *v1.CreateFileDownloadRequest) (*v1.FileDownload, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return f.uc.CreateFileDownload(ctx, who.UserID, req)
}

func (f *FileService) CreateFileUpload(ctx context.Context, req *v1.CreateFileUploadRequest) (*v1.UploadInfo, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return f.uc.CreateFileUpload(ctx, who.UserID, req)
}

func (f *FileService) GetFileUploadStatus(ctx context.Context, req *v1.GetFileUploadStatusRequest) (*v1.GetFileUploadStatusResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}

	info, err := f.uc.GetFileUploadStatus(ctx, authCtx.UserID, req.UploadId)
	if err != nil {
		return nil, err
	}

	return &v1.GetFileUploadStatusResponse{Info: info}, nil
}

func (f *FileService) CompleteFileUpload(ctx context.Context, req *v1.CompleteFileUploadRequest) (*v1.CompleteFileUploadResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	taskInfo, err := f.uc.CompleteFileUpload(ctx, authCtx.UserID, req.UploadId)
	if err != nil {
		return nil, err
	}
	return &v1.CompleteFileUploadResponse{Task: taskInfo}, nil
}

func (f *FileService) PresignDirectUploadParts(ctx context.Context, req *v1.PresignDirectUploadPartsRequest) (*v1.DirectUploadParts, error) {
	return f.uc.PresignDirectUploadParts(ctx, req)
}

func (f *FileService) CancelFileUpload(ctx context.Context, req *v1.CancelFileUploadRequest) (*v1.CancelFileUploadResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	err := f.uc.CancelFileUpload(ctx, authCtx.UserID, req.UploadId)
	if err != nil {
		return nil, err
	}
	return &v1.CancelFileUploadResponse{}, nil
}

func (f *FileService) CreateShare(ctx context.Context, req *v1.CreateShareRequest) (*v1.Share, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return f.uc.CreateShare(ctx, who.UserID, req)
}

func (f *FileService) ListShares(ctx context.Context, req *v1.ListSharesRequest) (*v1.ListSharesResponse, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return f.uc.ListShares(ctx, who.UserID, req)
}

func (f *FileService) UpdateShare(ctx context.Context, req *v1.UpdateShareRequest) (*v1.Share, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	return f.uc.UpdateShare(ctx, who.UserID, req)
}

func (f *FileService) DeleteShare(ctx context.Context, req *v1.ShareRequest) (*v1.DeleteShareResponse, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	if err := f.uc.DeleteShare(ctx, who.UserID, req.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteShareResponse{}, nil
}

func (f *FileService) GetShareMeta(ctx context.Context, req *v1.GetShareMetaRequest) (*v1.ShareMeta, error) {
	return f.uc.GetShareMeta(ctx, req.Token)
}

func (f *FileService) CreateShareSession(ctx context.Context, req *v1.CreateShareSessionRequest) (*v1.ShareSession, error) {
	return f.uc.CreateShareSession(ctx, req.Token, req.Code)
}

func (f *FileService) ListShareDir(ctx context.Context, req *v1.ListShareDirRequest) (*v1.ListShareDirResponse, error) {
	return f.uc.ListShareDir(ctx, req)
}

// ---- 文件来源 ----

func (f *FileService) ListFileSources(ctx context.Context, req *v1.ListFileSourcesRequest) (*v1.ListFileSourcesResponse, error) {
	return f.uc.ListFileSources(ctx, req)
}

func (f *FileService) CreateFileSource(ctx context.Context, req *v1.CreateFileSourceRequest) (*v1.CreateFileSourceResponse, error) {
	authCtx, ok := auth.FromContext(ctx)
	if !ok {
		return nil, biz.ErrTokenInvalid
	}
	info, err := f.uc.CreateFileSource(ctx, authCtx.UserID, req)
	if err != nil {
		return nil, err
	}
	return &v1.CreateFileSourceResponse{Info: info}, nil
}

func (f *FileService) UpdateFileSource(ctx context.Context, req *v1.UpdateFileSourceRequest) (*v1.UpdateFileSourceResponse, error) {
	if _, ok := auth.FromContext(ctx); !ok {
		return nil, biz.ErrTokenInvalid
	}
	info, err := f.uc.UpdateFileSource(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateFileSourceResponse{Info: info}, nil
}

func (f *FileService) DeleteFileSource(ctx context.Context, req *v1.DeleteFileSourceRequest) (*v1.DeleteFileSourceResponse, error) {
	if _, ok := auth.FromContext(ctx); !ok {
		return nil, biz.ErrTokenInvalid
	}
	if err := f.uc.DeleteFileSource(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteFileSourceResponse{}, nil
}

func (f *FileService) TestFileSource(ctx context.Context, req *v1.TestFileSourceRequest) (*v1.TestFileSourceResponse, error) {
	if _, ok := auth.FromContext(ctx); !ok {
		return nil, biz.ErrTokenInvalid
	}
	return f.uc.TestFileSource(ctx, req)
}
