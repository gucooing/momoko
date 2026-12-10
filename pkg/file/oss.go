package file

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "momoko/api/gen/v1"
)

// UploadPresignTTL 是直传地址（整文件 PUT 与各分片）的有效期；分片上传过期后续传时重签。
const UploadPresignTTL = 2 * time.Hour

// ossStore 基于 S3 兼容协议（minio-go），覆盖 AWS S3 / MinIO / 阿里云OSS(S3端点) / 腾讯COS / R2 等。
// 逻辑路径以 root(前缀) 为根；目录用「key 以 / 结尾」表示。
type ossStore struct {
	client *minio.Client
	bucket string
	root   string // 规整后的前缀（无首尾斜杠），"" 表示桶根
	// cacheControl 写入的对象都带上的 Cache-Control（公开访问时浏览器和 CDN 按它缓存、不回源）；空为不带
	cacheControl string
	// partSize 上传的分片大小（字节）：不超过它的文件整个一次 PUT
	partSize uint64
}

// ossPublicStore 填了公开访问地址的对象存储来源：能给出文件的公开链接（实现 Publisher）。
type ossPublicStore struct {
	*ossStore
	publicBase string // 公开访问地址（无尾斜杠）：对象链接 = publicBase + "/" + 转义后的 key
}

func newOSSStore(cfg Config) (Store, error) {
	if cfg.Endpoint == "" || cfg.Bucket == "" {
		return nil, errors.New("OSS 配置不完整：endpoint/bucket 必填")
	}
	opts := &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	}
	if cfg.PathStyle {
		opts.BucketLookup = minio.BucketLookupPath
	}
	client, err := minio.New(strings.TrimPrefix(strings.TrimPrefix(cfg.Endpoint, "https://"), "http://"), opts)
	if err != nil {
		return nil, err
	}
	s := &ossStore{
		client:       client,
		bucket:       cfg.Bucket,
		root:         strings.Trim(strings.ReplaceAll(cfg.Prefix, "\\", "/"), "/"),
		cacheControl: cacheControlOf(cfg.CacheMaxAge),
		partSize:     ossPartSizeOf(cfg.PartSizeMB),
	}
	if cfg.PublicURL == "" {
		return s, nil
	}
	return &ossPublicStore{
		ossStore:   s,
		publicBase: strings.TrimRight(cfg.PublicURL, "/"),
	}, nil
}

// ossPartSizeOf 来源设置的分片大小（MiB）对应的字节数；没设时用 DefaultOSSPartSizeMB。
func ossPartSizeOf(mb int64) uint64 {
	if mb <= 0 {
		mb = DefaultOSSPartSizeMB
	}
	return uint64(mb) << 20
}

// cacheControlOf 缓存时长（秒）对应的 Cache-Control；0 为不带。
func cacheControlOf(maxAge int64) string {
	if maxAge <= 0 {
		return ""
	}
	return "public, max-age=" + strconv.FormatInt(maxAge, 10)
}

// key 把逻辑路径转为对象 key。
func (s *ossStore) key(logical string) string {
	p := strings.Trim(strings.ReplaceAll(logical, "\\", "/"), "/")
	if s.root == "" {
		return p
	}
	if p == "" {
		return s.root
	}
	return s.root + "/" + p
}

// logical 把对象 key 转回逻辑路径（相对 root）。
func (s *ossStore) logical(key string) string {
	rel := strings.TrimPrefix(key, s.root)
	return strings.Trim(rel, "/")
}

// listPrefix 返回列举某目录所需的前缀（带尾斜杠，桶/根目录则为空或 root/）。
func (s *ossStore) listPrefix(dir string) string {
	base := s.key(dir)
	if base == "" {
		return ""
	}
	return base + "/"
}

func (s *ossStore) List(ctx context.Context, dir string, _ v1.FileSortField, _ bool) ([]*v1.FileEntryInfo, error) {
	prefix := s.listPrefix(dir)
	items := make([]*v1.FileEntryInfo, 0)
	for obj := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: false}) {
		if obj.Err != nil {
			return nil, obj.Err
		}
		name := strings.TrimSuffix(strings.TrimPrefix(obj.Key, prefix), "/")
		if name == "" || strings.Contains(name, "/") {
			continue
		}
		isDir := strings.HasSuffix(obj.Key, "/")
		items = append(items, &v1.FileEntryInfo{
			Name:       name,
			Path:       s.logical(obj.Key),
			IsDir:      isDir,
			Permission: "",
			Size:       uint64(obj.Size),
			UpdateTime: timestamppb.New(obj.LastModified),
		})
	}
	return items, nil
}

func (s *ossStore) Search(ctx context.Context, dir, keywords string, recursive bool) ([]*v1.FileEntryInfo, error) {
	prefix := s.listPrefix(dir)
	items := make([]*v1.FileEntryInfo, 0)
	for obj := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: recursive}) {
		if obj.Err != nil {
			return nil, obj.Err
		}
		name := path.Base(strings.TrimSuffix(obj.Key, "/"))
		if name == "" || (keywords != "" && !strings.Contains(name, keywords)) {
			continue
		}
		items = append(items, &v1.FileEntryInfo{
			Name:       name,
			Path:       s.logical(obj.Key),
			IsDir:      strings.HasSuffix(obj.Key, "/"),
			Size:       uint64(obj.Size),
			UpdateTime: timestamppb.New(obj.LastModified),
		})
	}
	return items, nil
}

func (s *ossStore) DirInfo(ctx context.Context, dir string) (*v1.FileDirectoryInfo, error) {
	entries, err := s.List(ctx, dir, 0, false)
	if err != nil {
		return nil, err
	}
	var dirCount, fileCount int64
	var totalSize uint64
	for _, e := range entries {
		if e.IsDir {
			dirCount++
		} else {
			fileCount++
			totalSize += e.Size
		}
	}
	name := path.Base(strings.Trim(dir, "/"))
	if name == "" || name == "." {
		name = "根目录"
	}
	return &v1.FileDirectoryInfo{
		Name:      name,
		Path:      strings.Trim(dir, "/"),
		DirCount:  dirCount,
		FileCount: fileCount,
		ItemCount: int64(len(entries)),
		TotalSize: totalSize,
	}, nil
}

func (s *ossStore) Stat(ctx context.Context, p string) (*v1.FileEntryInfo, error) {
	key := s.key(p)
	info, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err == nil {
		return &v1.FileEntryInfo{
			Name:       path.Base(key),
			Path:       s.logical(key),
			IsDir:      false,
			Size:       uint64(info.Size),
			UpdateTime: timestamppb.New(info.LastModified),
		}, nil
	}
	// 不是对象则尝试当作目录（前缀下有内容即视为目录存在）。
	for obj := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: key + "/", MaxKeys: 1, Recursive: true}) {
		if obj.Err == nil {
			return &v1.FileEntryInfo{Name: path.Base(key), Path: s.logical(key), IsDir: true}, nil
		}
	}
	return nil, errors.New("文件不存在")
}

func (s *ossStore) Open(ctx context.Context, p string) (io.ReadCloser, *v1.FileEntryInfo, error) {
	key := s.key(p)
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, nil, err
	}
	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		return nil, nil, errors.New("文件不存在")
	}
	entry := &v1.FileEntryInfo{
		Name:       path.Base(key),
		Path:       s.logical(key),
		Size:       uint64(info.Size),
		UpdateTime: timestamppb.New(info.LastModified),
	}
	return obj, entry, nil // *minio.Object 同时实现 io.Seeker，调用方可支持 Range
}

func (s *ossStore) Read(ctx context.Context, p string, max int64) ([]byte, error) {
	if max <= 0 {
		max = MaxLoadFileSize
	}
	obj, err := s.client.GetObject(ctx, s.bucket, s.key(p), minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer obj.Close()
	return io.ReadAll(io.LimitReader(obj, max))
}

// Write 大小已知，不超过 minio 的分片下限（16MiB，编辑器保存的文件都在此内）时一次 PUT。
func (s *ossStore) Write(ctx context.Context, p string, r io.Reader, size int64) error {
	_, err := s.client.PutObject(ctx, s.bucket, s.key(p), r, size, minio.PutObjectOptions{ContentType: "application/octet-stream", CacheControl: s.cacheControl})
	return err
}

func (s *ossStore) Create(ctx context.Context, item *v1.FileCreateItem) error {
	key := s.key(item.Path)
	if item.IsDir {
		_, err := s.client.PutObject(ctx, s.bucket, key+"/", bytes.NewReader(nil), 0, minio.PutObjectOptions{})
		return err
	}
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(item.Content), int64(len(item.Content)), minio.PutObjectOptions{CacheControl: s.cacheControl})
	return err
}

func (s *ossStore) Delete(ctx context.Context, paths []string) []*v1.FileOperationResult {
	results := make([]*v1.FileOperationResult, 0, len(paths))
	for _, p := range paths {
		result := &v1.FileOperationResult{Path: p}
		key := s.key(p)
		var failed error
		// 删除目录前缀下的所有对象。
		for obj := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: key + "/", Recursive: true}) {
			if obj.Err != nil {
				failed = obj.Err
				break
			}
			if err := s.client.RemoveObject(ctx, s.bucket, obj.Key, minio.RemoveObjectOptions{}); err != nil {
				failed = err
				break
			}
		}
		// 删除对象本身（文件或目录占位）。
		_ = s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
		_ = s.client.RemoveObject(ctx, s.bucket, key+"/", minio.RemoveObjectOptions{})
		if failed != nil {
			result.Message = failed.Error()
		} else {
			result.Success = true
		}
		results = append(results, result)
	}
	return results
}

func (s *ossStore) Rename(ctx context.Context, p, newName string) (string, error) {
	if strings.ContainsAny(newName, `/\`) {
		return "", errors.New("新名称不能包含路径")
	}
	srcKey := s.key(p)
	dstLogical := path.Join(path.Dir(strings.Trim(p, "/")), newName)
	if err := s.copyTree(ctx, srcKey, s.key(dstLogical)); err != nil {
		return "", err
	}
	s.Delete(ctx, []string{p})
	return dstLogical, nil
}

func (s *ossStore) CopyToDir(ctx context.Context, paths []string, targetDir string) []*v1.FileOperationResult {
	results := make([]*v1.FileOperationResult, 0, len(paths))
	for _, p := range paths {
		result := &v1.FileOperationResult{Path: p}
		dstKey := s.key(path.Join(strings.Trim(targetDir, "/"), path.Base(strings.Trim(p, "/"))))
		if err := s.copyTree(ctx, s.key(p), dstKey); err != nil {
			result.Message = err.Error()
		} else {
			result.Success = true
			result.Message = s.logical(dstKey)
		}
		results = append(results, result)
	}
	return results
}

func (s *ossStore) MoveToDir(ctx context.Context, paths []string, targetDir string) []*v1.FileOperationResult {
	results := s.CopyToDir(ctx, paths, targetDir)
	for i, r := range results {
		if r.Success {
			s.Delete(ctx, []string{paths[i]})
		}
	}
	return results
}

// copyTree 复制单个对象，或递归复制一个「目录前缀」下的所有对象。
func (s *ossStore) copyTree(ctx context.Context, srcKey, dstKey string) error {
	copied := false
	if _, err := s.client.StatObject(ctx, s.bucket, srcKey, minio.StatObjectOptions{}); err == nil {
		if _, err := s.client.CopyObject(ctx,
			minio.CopyDestOptions{Bucket: s.bucket, Object: dstKey},
			minio.CopySrcOptions{Bucket: s.bucket, Object: srcKey}); err != nil {
			return err
		}
		copied = true
	}
	for obj := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: srcKey + "/", Recursive: true}) {
		if obj.Err != nil {
			return obj.Err
		}
		rel := strings.TrimPrefix(obj.Key, srcKey)
		if _, err := s.client.CopyObject(ctx,
			minio.CopyDestOptions{Bucket: s.bucket, Object: dstKey + rel},
			minio.CopySrcOptions{Bucket: s.bucket, Object: obj.Key}); err != nil {
			return err
		}
		copied = true
	}
	if !copied {
		return errors.New("源不存在")
	}
	return nil
}

func (s *ossStore) Presign(ctx context.Context, p string, inline bool, ttl time.Duration) (string, error) {
	reqParams := make(url.Values)
	disposition := "attachment"
	if inline {
		disposition = "inline"
	}
	reqParams.Set("response-content-disposition", disposition+`; filename="`+path.Base(s.key(p))+`"`)
	u, err := s.client.PresignedGetObject(ctx, s.bucket, s.key(p), ttl, reqParams)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// PresignPut 签发 p 的整文件 PUT 直传：Content-Type、大小与缓存设置签进签名，浏览器须带上返回的请求头。
func (s *ossStore) PresignPut(ctx context.Context, p, contentType string, size int64, ttl time.Duration) (*SignedRequest, error) {
	send := map[string]string{"Content-Type": contentType}
	if s.cacheControl != "" {
		send["Cache-Control"] = s.cacheControl
	}
	signed := http.Header{}
	for k, v := range send {
		signed.Set(k, v)
	}
	signed.Set("Content-Length", strconv.FormatInt(size, 10))
	u, err := s.client.PresignHeader(ctx, http.MethodPut, s.bucket, s.key(p), ttl, nil, signed)
	if err != nil {
		return nil, err
	}
	return &SignedRequest{URL: u.String(), Headers: send}, nil
}

func (s *ossPublicStore) PublicURL(p string) string {
	parts := strings.Split(s.key(p), "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return s.publicBase + "/" + strings.Join(parts, "/")
}

func (s *ossStore) Caps() Caps {
	return Caps{Presign: true, Copy: true, Move: true, Compress: false, ResumableUpload: true}
}

// ---- 上传：浏览器按标准 S3 预签名直接传进桶，momoko 只签名（本地计算），不请求 OSS，也不记这次上传。----
// 不超过一片（来源设置的分片大小）的文件签一个整文件 PUT；更大的签一个建分片上传的 POST，浏览器拿到 UploadId 后
// 再来签各片 PUT、合并 POST 与中止 DELETE，上传、合并、取消都由浏览器直接请求桶。
// 来源设了缓存时长时，Cache-Control 签进整文件 PUT 或建分片上传的请求。

const (
	// DefaultOSSPartSizeMB 来源没设分片大小时的分片大小（MiB）。
	DefaultOSSPartSizeMB = 64
	// MinOSSPartSizeMB / MaxOSSPartSizeMB 分片大小的范围（MiB）：S3 单片最小 5MiB、最大 5GiB（一次 PUT 也最大 5GiB）。
	MinOSSPartSizeMB = 5
	MaxOSSPartSizeMB = 5 << 10
	// MaxOSSParts S3 一次分片上传最多的片数。
	MaxOSSParts = 10000
)

// StartDirectUpload 不超过一片的文件签一个整文件 PUT；更大的签一个建分片上传的 POST（文件大到按设置的分片大小会超过
// 10000 片时，分片加大到刚好不超过 10000 片）。
func (s *ossStore) StartDirectUpload(ctx context.Context, p string, size uint64) (*DirectUpload, error) {
	send := map[string]string{}
	signed := http.Header{}
	if s.cacheControl != "" {
		send["Cache-Control"] = s.cacheControl
		signed.Set("Cache-Control", s.cacheControl)
	}
	if size <= s.partSize {
		u, err := s.client.PresignHeader(ctx, http.MethodPut, s.bucket, s.key(p), UploadPresignTTL, nil, signed)
		if err != nil {
			return nil, err
		}
		return &DirectUpload{Put: &SignedRequest{URL: u.String(), Headers: send}, PartSize: size, TotalParts: 1}, nil
	}
	u, err := s.client.PresignHeader(ctx, http.MethodPost, s.bucket, s.key(p), UploadPresignTTL, url.Values{"uploads": {""}}, signed)
	if err != nil {
		return nil, err
	}
	partSize := max(s.partSize, (size+MaxOSSParts-1)/MaxOSSParts)
	return &DirectUpload{
		Create:     &SignedRequest{URL: u.String(), Headers: send},
		PartSize:   partSize,
		TotalParts: (size + partSize - 1) / partSize,
	}, nil
}

// PresignDirectParts 签各片 PUT、合并 POST 与中止 DELETE 的地址。
func (s *ossStore) PresignDirectParts(ctx context.Context, p, uploadID string, totalParts uint64) (*DirectParts, error) {
	sign := func(method string, params url.Values) (string, error) {
		params.Set("uploadId", uploadID)
		u, err := s.client.Presign(ctx, method, s.bucket, s.key(p), UploadPresignTTL, params)
		if err != nil {
			return "", err
		}
		return u.String(), nil
	}
	parts := &DirectParts{PartURLs: make(map[uint64]string, totalParts)}
	for n := uint64(1); n <= totalParts; n++ {
		u, err := sign(http.MethodPut, url.Values{"partNumber": {strconv.FormatUint(n, 10)}})
		if err != nil {
			return nil, err
		}
		parts.PartURLs[n] = u
	}
	var err error
	if parts.CompleteURL, err = sign(http.MethodPost, url.Values{}); err != nil {
		return nil, err
	}
	if parts.AbortURL, err = sign(http.MethodDelete, url.Values{}); err != nil {
		return nil, err
	}
	return parts, nil
}
