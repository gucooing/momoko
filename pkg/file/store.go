package file

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	v1 "momoko/api/gen/v1"
)

// Store 是可插拔的文件存储后端抽象：本地磁盘为默认实现，另有 OSS(S3) / FTP / WebDAV。
// path 为来源内的逻辑路径（本地=真实路径并受穿越保护；对象存储=key 前缀下的相对路径；FTP/WebDAV=远端路径）。
// 各实现自行做边界与穿越防护。
type Store interface {
	List(ctx context.Context, dir string, field v1.FileSortField, desc bool) ([]*v1.FileEntryInfo, error)
	Search(ctx context.Context, dir, keywords string, recursive bool) ([]*v1.FileEntryInfo, error)
	DirInfo(ctx context.Context, dir string) (*v1.FileDirectoryInfo, error)
	Stat(ctx context.Context, path string) (*v1.FileEntryInfo, error)
	// Open 打开文件用于串流（预览/下载）。返回的 ReadCloser 若同时实现 io.Seeker，调用方可支持 Range。
	Open(ctx context.Context, path string) (io.ReadCloser, *v1.FileEntryInfo, error)
	// Read 读取小文件全部内容（编辑器用），max<=0 表示用默认上限。
	Read(ctx context.Context, path string, max int64) ([]byte, error)
	// Write 以流写入/覆盖一个文件（保存、上传落地用），size 为写入的字节数。
	Write(ctx context.Context, path string, r io.Reader, size int64) error
	Create(ctx context.Context, item *v1.FileCreateItem) error
	Delete(ctx context.Context, paths []string) []*v1.FileOperationResult
	Rename(ctx context.Context, path, newName string) (string, error)
	// Caps 返回该来源支持的能力，供前端隐藏/禁用不支持的动作。
	Caps() Caps
}

// Upload 是一次经 momoko 落地的分片上传会话（本地、FTP、WebDAV；会话记在库里，可断点续传）：
// 分片经 momoko 的上传地址写进本地缓冲，收尾时放进来源。biz 在 PrepareUpload/CompleteUpload/CancelUpload 间盲传它。
type Upload struct {
	ID         string // 上传会话 id（= file_upload 行 id）
	UserID     string // 发起用户
	Path       string // 目标逻辑目录（本地来源为真实路径）
	FileName   string // 目标文件名
	FileSize   uint64
	PartSize   uint64
	TotalParts uint64

	// PartURL 由 biz 注入：某分片在 momoko 上的上传地址（要登录）。
	PartURL func(part uint64) string

	// PartURLs 由来源在 PrepareUpload 内填充：分片号→PUT 地址。
	PartURLs map[uint64]string
	// Uploaded 已完成分片号→hash：biz 以库里的分片表预填。
	Uploaded map[uint64]string
}

// Caps 描述一个来源支持的可选能力。
type Caps struct {
	Presign         bool // 支持预签名直链（启用 302 跳转的前提）
	Copy            bool // 支持复制
	Move            bool // 支持移动/剪切
	Compress        bool // 支持压缩/解压
	ResumableUpload bool // 支持断点续传上传
}

// SignedRequest 一个签好的请求：浏览器直接请求 URL 并带上 Headers（已签进签名，不带或不符会被来源拒绝）。
type SignedRequest struct {
	URL     string
	Headers map[string]string
}

// DirectUpload 一次直传的开头：整文件 PUT（Put），或浏览器自己 POST Create 建分片上传（拿到 UploadId 后再签各片）。
type DirectUpload struct {
	Put    *SignedRequest
	Create *SignedRequest
	// PartSize / TotalParts 分片上传的分片大小与片数
	PartSize   uint64
	TotalParts uint64
}

// DirectParts 一个分片上传各步的签名地址：各片 PUT、合并 POST（请求体为各片 ETag 的 XML）、中止 DELETE。
type DirectParts struct {
	PartURLs    map[uint64]string
	CompleteURL string
	AbortURL    string
}

// CapsForType 返回某来源类型的静态能力（供前端隐藏/禁用动作；与各 Store.Caps() 一致）。
func CapsForType(typ string) Caps {
	switch typ {
	case "", "local":
		return Caps{Presign: false, Copy: true, Move: true, Compress: true, ResumableUpload: true}
	case "oss":
		return Caps{Presign: true, Copy: true, Move: true, Compress: false, ResumableUpload: true}
	case "ftp":
		return Caps{Presign: false, Copy: false, Move: true, Compress: false, ResumableUpload: true}
	case "webdav":
		return Caps{Presign: false, Copy: true, Move: true, Compress: false, ResumableUpload: true}
	default:
		return Caps{}
	}
}

// 可选能力接口：biz 用类型断言探测，缺失即对前端返回「不支持」。
type (
	// Presigner 能生成直链预签名 URL（启用 302 的前提，目前仅对象存储支持）。
	Presigner interface {
		Presign(ctx context.Context, path string, inline bool, ttl time.Duration) (string, error)
	}
	// Publisher 能让浏览器把单个文件直传进来源、并给出文件的公开链接（头像、应用图标这类公开图片用；只有填了公开访问地址的对象存储来源支持）。
	Publisher interface {
		// PresignPut 签发单个文件的直传 PUT；Content-Type、大小与来源的缓存设置签进签名，上传时不符会被来源拒绝。
		PresignPut(ctx context.Context, path, contentType string, size int64, ttl time.Duration) (*SignedRequest, error)
		// PublicURL 返回文件的公开链接：公开访问地址 + 对象 key。
		PublicURL(path string) string
	}
	// BufferedUploader 上传经 momoko 落地（本地、FTP、WebDAV）：分片写进本地缓冲，收尾时放进来源，会话记在库里可断点续传。
	BufferedUploader interface {
		// PrepareUpload 填充各分片在 momoko 上的上传地址（u.PartURLs）。
		PrepareUpload(ctx context.Context, u *Upload) error
		// CompleteUpload 收尾：把缓冲放进来源。
		CompleteUpload(ctx context.Context, u *Upload) error
		// CancelUpload 中止并删掉缓冲。
		CancelUpload(ctx context.Context, u *Upload) error
	}
	// DirectUploader 浏览器按标准 S3 预签名直接传进来源（对象存储）：momoko 只签名，不请求来源，也不记这次上传。
	DirectUploader interface {
		// StartDirectUpload 不超过一片的文件签一个整文件 PUT；更大的签一个建分片上传的 POST。
		StartDirectUpload(ctx context.Context, path string, size uint64) (*DirectUpload, error)
		// PresignDirectParts 给浏览器建好的分片上传（uploadID）签各片、合并与中止的地址。
		PresignDirectParts(ctx context.Context, path, uploadID string, totalParts uint64) (*DirectParts, error)
	}
	// Copier 支持把若干文件/目录复制进目标目录。
	Copier interface {
		CopyToDir(ctx context.Context, paths []string, targetDir string) []*v1.FileOperationResult
	}
	// Mover 支持把若干文件/目录移动进目标目录。
	Mover interface {
		MoveToDir(ctx context.Context, paths []string, targetDir string) []*v1.FileOperationResult
	}
	// Archiver 支持压缩与解压（v1 仅本地实现）。
	Archiver interface {
		Compress(ctx context.Context, paths []string, targetPath string) (string, error)
		Unzip(ctx context.Context, path, targetPath string) (string, error)
	}
	// AsyncFinalizer 标记来源的上传收尾可能较慢（需把本地缓冲整流推送到远端），应作为后台任务执行
	//（biz 据此决定 CompleteUpload 是否返回异步任务）。仅缓冲型远端来源（FTP/WebDAV）实现。
	AsyncFinalizer interface {
		AsyncFinalize() bool
	}
)

// Config 是构造一个网络来源所需的（已解密）配置，字段为各类型的并集。
type Config struct {
	Type string // local / oss / ftp / webdav

	// OSS / S3
	Endpoint  string
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
	Prefix    string
	UseSSL    bool
	PathStyle bool
	// PublicURL 桶对外公开读取的地址（不带尾斜杠）；为空时这个来源不提供公开链接
	PublicURL string
	// CacheMaxAge 写入的对象带上 Cache-Control: public, max-age=<秒>，公开访问时浏览器和 CDN 在这段时间内不回源；0 为不带
	CacheMaxAge int64
	// PartSizeMB 上传的分片大小（MiB）：不超过一片的文件整个一次 PUT，更大的按它分片；0 为 DefaultOSSPartSizeMB
	PartSizeMB int64

	// FTP / WebDAV（BasePath 同时是本机目录来源的根目录）
	Host     string
	Port     int
	Username string
	Password string
	BasePath string
	TLS      bool

	// WebDAV
	URL string
}

// NewStore 按类型构造一个来源：local=限定在根目录内的本机目录（BasePath 必填，须为已存在目录的绝对路径），
// 其余为网络来源。整机本地磁盘（内置默认来源）用 NewLocalStore(SystemPath)。
func NewStore(cfg Config) (Store, error) {
	switch cfg.Type {
	case "local":
		return newLocalSourceStore(cfg.BasePath)
	case "oss":
		return newOSSStore(cfg)
	case "ftp":
		return newFTPStore(cfg)
	case "webdav":
		return newWebDAVStore(cfg)
	default:
		return nil, errors.New("不支持的文件来源类型")
	}
}

// LocalStore 是本地磁盘的 Store 实现，包装既有 FileOper（行为与历史一致）。
type LocalStore struct {
	oper *FileOper
}

// NewLocalStore 创建本地来源；basePath 为 SystemPath("") 时为系统级（含 Windows 盘符虚拟根）。
func NewLocalStore(basePath string) (*LocalStore, error) {
	oper, err := NewFileOper(basePath)
	if err != nil {
		return nil, err
	}
	return &LocalStore{oper: oper}, nil
}

// newLocalSourceStore 构造本机目录来源：根目录必须是已存在目录的绝对路径，来源内全部操作限定在根内（穿越防护见 FileOper）。
func newLocalSourceStore(root string) (Store, error) {
	root = strings.TrimSpace(root)
	if root == "" || !filepath.IsAbs(root) {
		return nil, errors.New("本机目录来源的根目录必须是绝对路径")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, errors.New("根目录不存在")
	}
	if !info.IsDir() {
		return nil, errors.New("根目录不是文件夹")
	}
	return NewLocalStore(root)
}

// ResolveLocalPath 把某本地根（basePath，""=系统全盘）下的逻辑路径解析为真实路径，并做穿越防护。
// 供需要真实文件系统路径的本地场景（下载、分享打包）使用，避免业务层依赖 FileOper。
func ResolveLocalPath(basePath, logical string) (string, error) {
	oper, err := NewFileOper(basePath)
	if err != nil {
		return "", err
	}
	return oper.ResolveRealPath(logical)
}

// EnsureLocalDir 返回 logical 对应目录的真实路径，目录不存在时先创建（例如上传到还没有的目录）。
// 目标必须在 basePath 之内：先按字面路径检查，再把已存在的最深一级祖先解析成真实路径（拒绝借符号链接越出
// basePath），只在它下面创建缺少的部分，最后按真实路径再检查一次。
func EnsureLocalDir(basePath, logical string) (string, error) {
	oper, err := NewFileOper(basePath)
	if err != nil {
		return "", err
	}
	if oper.basePath == SystemPath {
		target, err := oper.ResolveRealPathLoose(logical)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(target, 0o755); err != nil {
			return "", err
		}
		return oper.ResolveRealPath(target)
	}
	target, err := oper.ResolveRealPathLoose(logical)
	if err != nil {
		return "", err
	}
	existing := target
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return "", errors.New("路径不存在")
		}
		existing = parent
	}
	realExisting, err := oper.ResolveRealPath(existing)
	if err != nil {
		return "", err
	}
	rest, err := filepath.Rel(existing, target)
	if err != nil {
		return "", errors.New("路径不存在")
	}
	if err := os.MkdirAll(filepath.Join(realExisting, rest), 0o755); err != nil {
		return "", err
	}
	return oper.ResolveRealPath(target)
}

func (s *LocalStore) List(_ context.Context, dir string, field v1.FileSortField, desc bool) ([]*v1.FileEntryInfo, error) {
	return s.oper.ListDir(dir, field, desc)
}

func (s *LocalStore) Search(_ context.Context, dir, keywords string, recursive bool) ([]*v1.FileEntryInfo, error) {
	return s.oper.QueryDir(dir, keywords, recursive)
}

func (s *LocalStore) DirInfo(_ context.Context, dir string) (*v1.FileDirectoryInfo, error) {
	return s.oper.DirInfo(dir)
}

func (s *LocalStore) Stat(_ context.Context, path string) (*v1.FileEntryInfo, error) {
	real, err := s.oper.ResolveRealPath(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, errors.New("文件不存在")
	}
	return toFileEntryInfo(info, real), nil
}

func (s *LocalStore) Open(_ context.Context, path string) (io.ReadCloser, *v1.FileEntryInfo, error) {
	real, err := s.oper.ResolveRealPath(path)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(real)
	if err != nil {
		return nil, nil, errors.New("文件不存在")
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, nil, errors.New("目标是目录")
	}
	return f, toFileEntryInfo(info, real), nil
}

func (s *LocalStore) Read(_ context.Context, path string, _ int64) ([]byte, error) {
	return s.oper.LoadFile(path)
}

func (s *LocalStore) Write(_ context.Context, path string, r io.Reader, _ int64) error {
	realDir, err := s.oper.ResolveRealPath(filepath.Dir(path))
	if err != nil {
		return err
	}
	target := filepath.Join(realDir, filepath.Base(path))
	// 已存在则就地截断覆写（权限/属主不变）；不存在则按系统默认权限（umask）新建。
	f, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r)
	return err
}

func (s *LocalStore) Create(_ context.Context, item *v1.FileCreateItem) error {
	return s.oper.Create(item)
}

func (s *LocalStore) Delete(_ context.Context, paths []string) []*v1.FileOperationResult {
	return s.oper.BatchDelete(paths)
}

func (s *LocalStore) Rename(_ context.Context, path, newName string) (string, error) {
	return s.oper.Rename(path, newName)
}

func (s *LocalStore) Caps() Caps {
	return Caps{Presign: false, Copy: true, Move: true, Compress: true, ResumableUpload: true}
}

// 本地实现可选能力（委托 FileOper；忽略 ctx）。
func (s *LocalStore) CopyToDir(_ context.Context, paths []string, targetDir string) []*v1.FileOperationResult {
	return s.oper.CopyToDir(paths, targetDir)
}

func (s *LocalStore) MoveToDir(_ context.Context, paths []string, targetDir string) []*v1.FileOperationResult {
	return s.oper.MoveToDir(paths, targetDir)
}

func (s *LocalStore) Compress(_ context.Context, paths []string, targetPath string) (string, error) {
	return s.oper.BatchCompress(paths, targetPath)
}

func (s *LocalStore) Unzip(_ context.Context, path, targetPath string) (string, error) {
	return s.oper.Unzip(path, targetPath)
}

// ---- 本地分片上传：分片经 momoko 的上传地址落本地缓冲，收尾时落到目标真实路径 ----
// 覆盖同名文件只替换内容，绝不改动原文件的权限位与属主属组；新文件的权限交给系统默认（umask）。

func (s *LocalStore) PrepareUpload(_ context.Context, u *Upload) error {
	fillPartURLs(u)
	return nil
}

func (s *LocalStore) CompleteUpload(_ context.Context, u *Upload) error {
	finalPath := filepath.Join(u.Path, u.FileName)
	if u.TotalParts == 0 { // 空文件无分片：已存在则就地截断（元数据不变），否则按系统默认权限新建
		f, err := os.OpenFile(finalPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o666)
		if err != nil {
			return fmt.Errorf("创建文件失败: %w", err)
		}
		return f.Close()
	}
	bufPath := bufferPath(true, u.Path, u.FileName, u.ID)
	if err := verifyBuffer(bufPath, uint64(len(u.Uploaded)), u.TotalParts, u.FileSize); err != nil {
		return err
	}
	return placeFile(bufPath, finalPath)
}

func (s *LocalStore) CancelUpload(_ context.Context, u *Upload) error {
	if err := os.Remove(bufferPath(true, u.Path, u.FileName, u.ID)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ---- 缓冲型上传共用助手（本地/FTP/WebDAV）----

// fillPartURLs 用注入的 PartURL 把各分片填成 momoko 上的上传地址（前端逐片 PUT 到 momoko）。
func fillPartURLs(u *Upload) {
	u.PartURLs = make(map[uint64]string, u.TotalParts)
	if u.PartURL == nil {
		return
	}
	for i := uint64(1); i <= u.TotalParts; i++ {
		u.PartURLs[i] = u.PartURL(i)
	}
}

// verifyBuffer 校验缓冲文件已齐备：分片数齐全且文件实际大小等于声明大小。
// 每片大小/偏移已在分片接收（UploadFilePart）时校验，这里只把关「漏片」与「总长」。
func verifyBuffer(bufPath string, partCount, totalParts, fileSize uint64) error {
	if partCount != totalParts {
		return fmt.Errorf("分片未上传完成：%d/%d", partCount, totalParts)
	}
	fi, err := os.Stat(bufPath)
	if err != nil {
		return fmt.Errorf("临时文件缺失: %w", err)
	}
	if uint64(fi.Size()) != fileSize {
		return fmt.Errorf("文件大小不一致：实际 %d，声明 %d", fi.Size(), fileSize)
	}
	return nil
}

// completeBufferedRemote 把缓冲文件整流推送到远端来源，成功后删缓冲。供 FTP/WebDAV 等缓冲型远端共用。
func completeBufferedRemote(ctx context.Context, dst Store, u *Upload) error {
	finalPath := path.Join(u.Path, u.FileName)
	if u.TotalParts == 0 { // 空文件直接写空对象
		return dst.Write(ctx, finalPath, strings.NewReader(""), 0)
	}
	bufPath := bufferPath(false, u.Path, u.FileName, u.ID)
	if err := verifyBuffer(bufPath, uint64(len(u.Uploaded)), u.TotalParts, u.FileSize); err != nil {
		return err
	}
	f, err := os.Open(bufPath)
	if err != nil {
		return fmt.Errorf("打开临时文件失败: %w", err)
	}
	if err := dst.Write(ctx, finalPath, f, int64(u.FileSize)); err != nil {
		_ = f.Close()
		return fmt.Errorf("上传到来源失败: %w", err)
	}
	_ = f.Close()
	_ = os.Remove(bufPath)
	return nil
}

// cancelBufferedRemote 删除远端缓冲型上传的本地缓冲。
func cancelBufferedRemote(u *Upload) error {
	if err := os.Remove(bufferPath(false, u.Path, u.FileName, u.ID)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
