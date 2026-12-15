// Package agentgit 是 Agent 功能用到的 Git 操作：读仓库信息、克隆、建工作树，以及右侧「Git」标签里的状态、diff、暂存、提交、分支、同步、储藏、历史。
// 读分支直接看 .git（列表里每行都要用，不起进程），其它操作调用服务器上的 git 命令，diff 也用 git 自己的输出。
package agentgit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// maxPatch 单个文件的改动最多带多少字节的 diff。
const maxPatch = 256 * 1024

// gitWaitDelay 超时结束 git 之后最多再等它的输出这么久。
const gitWaitDelay = 3 * time.Second

// Info 读目录的 Git 信息：是不是仓库、当前分支（游离状态给短哈希）。
func Info(dir string) (isGit bool, branch string) {
	headDir := gitDirOf(dir)
	if headDir == "" {
		return false, ""
	}
	raw, err := os.ReadFile(filepath.Join(headDir, "HEAD"))
	if err != nil {
		return false, ""
	}
	head := strings.TrimSpace(string(raw))
	if ref, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok {
		return true, ref
	}
	if len(head) >= 7 {
		return true, head[:7]
	}
	return true, ""
}

// gitEnv 跑 git 用的环境：不停下来问任何东西。用户名密码用服务器上已经配好的凭证（凭证管理器也不弹窗）；
// 要写说明的地方（合并、继续变基、还原）直接用默认的说明，不打开编辑器。
func gitEnv() []string {
	return append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "LC_ALL=C",
		"GIT_EDITOR=:", "GIT_SEQUENCE_EDITOR=:", "GIT_MERGE_AUTOEDIT=no",
	)
}

// Run 在 dir 里跑一条 git 命令，返回标准输出；失败时错误是 git 自己说的最后一句原因。
func Run(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	// 超时结束 git 后不再等它的输出：Windows 上 git 是个外壳，结束它后真正干活的子进程还占着管道
	cmd.WaitDelay = gitWaitDelay
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", errors.New("服务器上没有安装 git")
		}
		lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		msg := strings.TrimSpace(lines[len(lines)-1])
		msg = strings.TrimPrefix(strings.TrimPrefix(msg, "fatal: "), "error: ")
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return stdout.String(), nil
}

func lines(out string) []string {
	var res []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			res = append(res, line)
		}
	}
	return res
}

// RepoName 从仓库地址里取仓库名。
func RepoName(gitURL string) string {
	s := strings.TrimRight(strings.TrimSpace(gitURL), "/")
	s = strings.TrimSuffix(s, ".git")
	if i := strings.LastIndexAny(s, "/:"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

// Clone 把仓库克隆到 path；branch 为空用默认分支，depth 大于 0 时做浅克隆。
func Clone(ctx context.Context, gitURL, branch, path string, depth int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	args := []string{"clone"}
	if branch != "" {
		args = append(args, "--branch", branch)
	}
	if depth > 0 {
		args = append(args, "--depth", fmt.Sprint(depth))
	}
	args = append(args, gitURL, path)
	_, err := Run(ctx, filepath.Dir(path), args...)
	return err
}

// Mark 文件树里一个路径的改动标记。
type Mark int

const (
	MarkNone Mark = iota
	MarkModified
	MarkAdded
	MarkConflicted
	// MarkContains 目录：里面有改动
	MarkContains
)

// Marks 仓库 dir 里子目录 sub（相对路径，空为整个仓库）下有没提交的改动的路径（相对 dir）和它们的标记；
// 含有改动的目录标成 MarkContains。只让 git 看这个子目录。
func Marks(ctx context.Context, dir, sub string) (map[string]Mark, error) {
	spec := "."
	if sub = strings.Trim(filepath.ToSlash(sub), "/"); sub != "" {
		spec = sub
	}
	out, err := Run(ctx, dir, "-c", "core.quotepath=off", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--", spec)
	if err != nil {
		return nil, err
	}
	marks := map[string]Mark{}
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		entry := entries[i]
		if len(entry) < 4 {
			continue
		}
		code, path := entry[:2], entry[3:]
		if code[0] == 'R' || code[0] == 'C' {
			// -z 时改名的原路径跟在后面单独一项
			i++
		}
		mark := MarkModified
		switch {
		case conflictCodes[code] != ConflictNone:
			mark = MarkConflicted
		case code == "??" || strings.Contains(code, "A"):
			mark = MarkAdded
		}
		marks[path] = mark
		for d := pathpkg.Dir(path); d != "." && d != "/" && marks[d] == MarkNone; d = pathpkg.Dir(d) {
			marks[d] = MarkContains
		}
	}
	return marks, nil
}

// FindFiles 仓库里文件名或路径含 keyword（不分大小写）的文件（已跟踪的加上没被忽略的新文件），路径相对 dir，
// 只看 dir 这个子目录。最多 limit 个，多了 truncated 为 true。
func FindFiles(ctx context.Context, dir, keyword string, limit int) (files []string, truncated bool, err error) {
	args := []string{"-c", "core.quotepath=off", "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--"}
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		args = append(args, ":(icase,glob)**/*"+globEscape(keyword)+"*", ":(icase,glob)**/*"+globEscape(keyword)+"*/**")
	}
	out, err := Run(ctx, dir, args...)
	if err != nil {
		return nil, false, err
	}
	seen := map[string]bool{}
	for _, f := range strings.Split(out, "\x00") {
		if f == "" || seen[f] {
			continue
		}
		if len(files) == limit {
			return files, true, nil
		}
		seen[f] = true
		files = append(files, f)
	}
	return files, false, nil
}

// globEscape 转义 glob 里的特殊字符。
func globEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(s)
}

// Hit 内容搜索的一处结果。
type Hit struct {
	Path string
	Line int
	Text string
}

// Grep 在 dir 里按内容搜（字面匹配，跳过二进制文件和被 .gitignore 忽略的文件；不是仓库的目录也能搜）。
// 最多 limit 处，多了 truncated 为 true。
func Grep(ctx context.Context, dir, query string, caseSensitive bool, limit int) (hits []Hit, truncated bool, err error) {
	args := []string{"-c", "core.quotepath=off", "grep", "--no-index", "--exclude-standard", "-I", "-n", "-z", "-F", "--no-color"}
	if !caseSensitive {
		args = append(args, "-i")
	}
	args = append(args, "-e", query)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Env = dir, gitEnv()
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		// 没搜到时退出码是 1，什么也不说
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 && strings.TrimSpace(stderr.String()) == "" {
			return nil, false, nil
		}
		if msg := tailLines(stderr.String(), 3); msg != "" {
			return nil, false, errors.New(msg)
		}
		return nil, false, err
	}
	out := stdout.String()
	for _, line := range strings.Split(out, "\n") {
		// -z：路径\0行号\0内容
		parts := strings.SplitN(line, "\x00", 3)
		if len(parts) != 3 {
			continue
		}
		n, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		if len(hits) == limit {
			return hits, true, nil
		}
		hits = append(hits, Hit{Path: parts[0], Line: n, Text: parts[2]})
	}
	return hits, false, nil
}
