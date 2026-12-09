package biz

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"

	v1 "momoko/api/gen/v1"
	"momoko/pkg/agentfs"
	agentskillpkg "momoko/pkg/agentskill"
	"momoko/pkg/response"
)

// Agent 页面上的文件进出都走 Momoko 标准的文件接口，不经 JSON 传内容：
//   - 取：FileDownloads 给下载地址（/api/v1/downloads/{凭证}），浏览器直接拿原样字节，图片用 <img src> 显示；
//   - 传：CreateUpload 走文件模块的暂存上传（FileUsecase.StageUpload），发消息、导入技能时按 upload_id 取走（FileUsecase.TakeUpload）。

// localPath 页面给的路径换成本机的绝对路径：绝对路径原样（file:// 地址在 Windows 上的路径部分是 /C:/…，去掉开头的 /），
// 相对路径接在 base 后面，不能跳出 base。认不出为空。
func localPath(base, p string) string {
	p = strings.TrimSpace(p)
	if runtime.GOOS == "windows" && len(p) >= 3 && (p[0] == '/' || p[0] == '\\') && p[2] == ':' {
		p = p[1:]
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	full, err := agentfs.SafeJoin(base, p)
	if err != nil {
		return ""
	}
	return full
}

// within full 在不在 roots 里的某一个目录下面。
func within(roots []string, full string) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(root, full)
		if err == nil && !filepath.IsAbs(rel) && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// FileDownloads 会话（新会话页还没有会话时是工作区）里文件的下载地址（在浏览器里打开）。路径相对工作目录，或者是绝对路径；
// uploads 时相对会话的附件目录。只给会话目录、工作目录、附加目录（工作区时是工作区目录）里的文件，
// 不在这些目录里、不是文件的那一项为空。
func (uc *AgentUsecase) FileDownloads(ctx context.Context, req *v1.AgentFileDownloadsRequest) ([]string, error) {
	userID, err := agentUserID(ctx)
	if err != nil {
		return nil, err
	}
	var base string
	var roots []string
	switch {
	case req.GetSessionId() != "":
		s, err := uc.getSession(ctx, req.GetSessionId())
		if err != nil {
			return nil, err
		}
		base = s.Cwd
		if req.GetUploads() {
			base = uc.sessionDir(s.ID, "uploads")
		}
		roots = append([]string{uc.sessionDir(s.ID), s.Cwd}, s.ExtraDirs...)
	case req.GetWorkspaceId() != "":
		w, err := uc.getWorkspace(ctx, req.GetWorkspaceId())
		if err != nil {
			return nil, err
		}
		base, roots = w.Path, []string{w.Path}
	default:
		return nil, response.BadRequest("缺少会话或工作区")
	}
	urls := make([]string, len(req.GetPaths()))
	for i, p := range req.GetPaths() {
		full := localPath(base, p)
		if full == "" || !within(roots, full) || !agentfs.IsFile(full) {
			continue
		}
		dl, err := uc.downloads.Issue(userID, Download{Path: full, Inline: true})
		if err != nil {
			return nil, err
		}
		urls[i] = dl.Url
	}
	return urls, nil
}

// CreateUpload 上传一个文件（消息附件、技能压缩包）：文件模块的暂存上传，同一个文件传完了的直接返回已完成。
func (uc *AgentUsecase) CreateUpload(ctx context.Context, req *v1.AgentUploadRequest) (*v1.UploadInfo, error) {
	userID, err := agentUserID(ctx)
	if err != nil {
		return nil, err
	}
	return uc.uploads.StageUpload(ctx, userID, req.GetFileName(), req.GetFileSize(), req.GetHash(), agentskillpkg.MaxArchive)
}
