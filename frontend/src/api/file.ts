import request from '@/utils/request'
import type {
  GetFileSystemListRequest,
  GetFileSystemListResponse,
  GetFileSystemTreeResponse,
  CreateFileSystemResponse,
  RenameFileSystemResponse,
  BatchDeleteFileSystemResponse,
  CopyFileSystemResponse,
  CutFileSystemResponse,
  BatchCompressFileSystemResponse,
  UnzipFileSystemResponse,
  EditFileSystemFileResponse,
  FileDownload,
  UploadInfo,
  GetFileUploadStatusResponse,
  CompleteFileUploadResponse,
  CancelFileUploadResponse,
  DirectUploadParts,
  PresignDirectUploadPartsRequest,
} from '@/types/v1/file'

// 系统级文件管理 HTTP 封装（ts_proto 仅出类型，请求函数手写）。
// bytes 字段（open.info / edit.content / create.info.content）以 base64 字符串传输，
// 由调用方（fileClient）负责编解码，这里只负责路由与透传。
// sourceId 为文件来源（空=本地磁盘），由 fileClient 透传。

// 列表
export const getFileSystemList = (params: GetFileSystemListRequest) =>
  request.get<GetFileSystemListResponse>('/file/system', { params })

// 目录树（懒加载）
export const getFileSystemTree = (path: string, sourceId = '') =>
  request.get<GetFileSystemTreeResponse>('/file/system/tree', { params: { path, sourceId } })

// 创建文件/目录（content 为 base64 文本，目录时省略）
export const createFileSystem = (
  info: { path: string; isDir: boolean; content?: string },
  sourceId = '',
) => request.post<CreateFileSystemResponse>('/file/system/create', { info, sourceId })

// 重命名
export const renameFileSystem = (path: string, newName: string, sourceId = '') =>
  request.post<RenameFileSystemResponse>('/file/system/rename', { path, newName, sourceId })

// 批量删除
export const batchDeleteFileSystem = (paths: string[], sourceId = '') =>
  request.post<BatchDeleteFileSystemResponse>('/file/system/deletes', { paths, sourceId })

// 复制（异步任务）
export const copyFileSystem = (paths: string[], targetPath: string, sourceId = '') =>
  request.post<CopyFileSystemResponse>('/file/system/copy', { paths, targetPath, sourceId })

// 剪切（异步任务）
export const cutFileSystem = (paths: string[], targetPath: string, sourceId = '') =>
  request.post<CutFileSystemResponse>('/file/system/cut', { paths, targetPath, sourceId })

// 压缩
export const batchCompressFileSystem = (paths: string[], targetPath?: string, sourceId = '') =>
  request.post<BatchCompressFileSystemResponse>('/file/system/compress', { paths, targetPath, sourceId })

// 解压
export const unzipFileSystem = (path: string, targetPath?: string, sourceId = '') =>
  request.post<UnzipFileSystemResponse>('/file/system/unzip', { path, targetPath, sourceId })

// 编辑文件（content 为 base64 字符串）
export const editFileSystemFile = (path: string, content: string, sourceId = '') =>
  request.post<EditFileSystemFileResponse>('/file/system/edit/file', { path, content, sourceId })

// 登记下载凭证（inline=true 在浏览器里预览）
export const createFileDownload = (path: string, sourceId = '', inline = false) =>
  request.post<FileDownload>('/file/downloads', { path, sourceId, inline })

// 开始一次上传：对象存储来源回预签名直传（info.direct），其余来源开始或续传上传会话
export const createFileUpload = (data: { path: string; fileName: string; fileSize: number; hash: string; sourceId?: string }) =>
  request.post<UploadInfo>('/file/uploads', data, { silent: true })

// 上传队列用的接口都不弹提示（silent）：出错记在队列的条目上，一批传完由队列汇总提示一次，
// 上传整个文件夹时不会每个文件弹一条。

// 上传状态
export const getFileUploadStatus = (uploadId: string) =>
  request.get<GetFileUploadStatusResponse>('/file/upload/status', { params: { uploadId }, silent: true })

// 完成上传（合并分片）
export const completeFileUpload = (uploadId: string) =>
  request.post<CompleteFileUploadResponse>('/file/upload/complete', { uploadId }, { silent: true })

// 取消上传
export const cancelFileUpload = (uploadId: string) =>
  request.post<CancelFileUploadResponse>('/file/upload/cancel', { uploadId }, { silent: true })

// 对象存储分片上传（浏览器自己在桶上建的）：签各片 PUT、合并 POST、中止 DELETE 的地址
export const presignDirectUploadParts = (data: PresignDirectUploadPartsRequest) =>
  request.post<DirectUploadParts>('/file/direct-upload/parts', data, { silent: true })
