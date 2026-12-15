package claudesdk

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// 会话文件在哪：配置目录、工作目录对应的项目目录名、git worktree，以及按会话 id 找文件。

// nameMax 项目目录名的最长长度，再长就截断后加哈希。
const nameMax = 200

var (
	sessionIDPattern  = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	dirNameOverride   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	reservedDeviceRE  = regexp.MustCompile(`(?i)^(?:con|prn|aux|nul|com[0-9]|lpt[0-9])$`)
	windowsDrivePath  = regexp.MustCompile(`(?s)^([A-Za-z]):[\\/]+(.*)$`)
	windowsShareRoot  = regexp.MustCompile(`^\\\\[^\\]+\\[^\\]+$`)
	pathSeparatorsRun = regexp.MustCompile(`[\\/]+`)
)

// validSessionID 会话 id 是不是 UUID。
func validSessionID(id string) bool { return sessionIDPattern.MatchString(id) }

// ConfigDir Claude Code 的配置目录：CLAUDE_CONFIG_DIR，没设就是 ~/.claude。
func ConfigDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

// projectsDir 放各项目会话的目录。
func projectsDir() string { return filepath.Join(ConfigDir(), "projects") }

var (
	// caseInsensitivePaths 找项目目录时路径是否不分大小写（Windows）
	caseInsensitivePaths = runtime.GOOS == "windows"
	// caseInsensitiveCompare 判断会话属于哪个目录时是否不分大小写（Windows、macOS）
	caseInsensitiveCompare = runtime.GOOS == "windows" || runtime.GOOS == "darwin"
)

// foldPath Windows 上路径比较前转小写。
func foldPath(p string) string {
	if caseInsensitivePaths {
		return strings.ToLower(p)
	}
	return p
}

// sanitizeName 按 UTF-16 码元把英文字母和数字以外的都换成 -。
func sanitizeName(p string) string {
	units := utf16.Encode([]rune(p))
	b := make([]byte, len(units))
	for i, u := range units {
		switch {
		case u >= 'a' && u <= 'z', u >= 'A' && u <= 'Z', u >= '0' && u <= '9':
			b[i] = byte(u)
		default:
			b[i] = '-'
		}
	}
	return string(b)
}

// nameHash 长目录名后缀的哈希：路径的 32 位字符串哈希取绝对值，36 进制。
func nameHash(p string) string {
	var h int32
	for _, u := range utf16.Encode([]rune(p)) {
		h = h*31 + int32(u)
	}
	return strconv.FormatInt(abs64(int64(h)), 36)
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// hashedName 工作目录按路径算出的项目目录名，太长的截断后加哈希。
func hashedName(p string) string {
	s := sanitizeName(p)
	if len(s) <= nameMax {
		return s
	}
	return s[:nameMax] + "-" + nameHash(p)
}

// projectName 工作目录对应的项目目录名；设了 CLAUDE_CONFIG_DIR 时 CLAUDE_CODE_PROJECT_DIR_NAME 可以指定一个固定的名字。
func projectName(p string) string {
	if os.Getenv("CLAUDE_CONFIG_DIR") != "" {
		if n := os.Getenv("CLAUDE_CODE_PROJECT_DIR_NAME"); dirNameOverride.MatchString(n) && !reservedDeviceRE.MatchString(n) {
			return n
		}
	}
	return hashedName(p)
}

// realPath 解开符号链接后的绝对路径（Windows 上同时得到真实的大小写）；解不开就原样返回。
func realPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	r, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return p
	}
	return r
}

// candidatePaths 一个目录要找会话的路径：真实路径；Windows 上真实路径与给的盘符路径不同（如 subst 映射）时再加上给的那个。
func candidatePaths(given, real string) []string {
	if runtime.GOOS != "windows" {
		return []string{real}
	}
	m := windowsDrivePath.FindStringSubmatch(given)
	if m == nil {
		if windowsShareRoot.MatchString(real) {
			return []string{real, real + `\`}
		}
		return []string{real}
	}
	drive, rest := m[1], strings.TrimRight(m[2], `\/`)
	var want []string
	if rest != "" {
		want = pathSeparatorsRun.Split(rest, -1)
	}
	have := pathSeparatorsRun.Split(strings.TrimRight(real, `\/`), -1)
	extra := len(have) - len(want)
	if extra < 1 {
		return []string{real}
	}
	for i, w := range want {
		if h := have[extra+i]; jsLen(w) != jsLen(h) || strings.ToLower(w) != strings.ToLower(h) {
			return []string{real}
		}
	}
	if extra == 1 && strings.ToLower(have[0]) == strings.ToLower(drive+":") {
		return []string{real}
	}
	return []string{real, drive + `:\` + strings.Join(want, `\`)}
}

// worktrees 目录所在 git 仓库的全部 worktree 路径（git 报的原样），不是仓库或没有 git 时为空。
func worktrees(dir string) []string {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, git, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=", "worktree", "list", "--porcelain")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_REFERENCE_BACKEND=files")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			paths = append(paths, p)
		}
	}
	return paths
}

// readDirNames 目录里的名字，按系统返回的顺序（与 Node 的 readdir 一致，不排序）。
func readDirNames(dir string) ([]string, error) {
	entries, err := readDirEntries(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names, nil
}

// readDirEntries 目录项，按系统返回的顺序。
func readDirEntries(dir string) ([]os.DirEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1)
}

// isListableDir 能当目录读。
func isListableDir(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = f.ReadDir(1)
	return err == nil || errors.Is(err, io.EOF)
}

// projectDirs 一个工作目录的会话可能放在哪些项目目录：按名字算出的那个；名字太长被截断时，
// 再找前缀相同、里面的会话确实属于这个目录的（截断后的哈希可能是别的程序算的）。
func projectDirs(p string) []string {
	root := projectsDir()
	var dirs []string
	exact := filepath.Join(root, projectName(p))
	if isListableDir(exact) {
		dirs = append(dirs, exact)
	}
	if alt := hashedName(p); alt != projectName(p) {
		if d := filepath.Join(root, alt); isListableDir(d) {
			dirs = append(dirs, d)
		}
		return dirs
	}
	full := sanitizeName(p)
	if len(full) <= nameMax {
		return dirs
	}
	prefix := foldPath(full[:nameMax] + "-")
	entries, err := readDirEntries(root)
	if err != nil {
		return dirs
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(foldPath(e.Name()), prefix) {
			continue
		}
		d := filepath.Join(root, e.Name())
		if foldPath(d) != foldPath(exact) && holdsSessionOf(d, p) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// holdsSessionOf 项目目录里是否有会话记的工作目录就是 p（按目录名规则比较）。
func holdsSessionOf(dir, p string) bool {
	want := sanitizeName(p)
	entries, err := readDirEntries(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		ht := readHeadTail(filepath.Join(dir, e.Name()))
		if ht == nil {
			continue
		}
		cwd, ok := ht.recordedCwd()
		if !ok {
			continue
		}
		if got := sanitizeName(cwd); got == want || caseInsensitivePaths && strings.EqualFold(got, want) {
			return true
		}
	}
	return false
}

// sessionFile 找到的会话文件。
type sessionFile struct {
	path string
	// projectPath 按目录找到时是那个目录，在全部项目里找到时为空
	projectPath string
	size        int64
}

// findSession 按会话 id 找会话文件（不为空的）：给了目录就在它和它的 worktree 的项目目录里找，否则在全部项目目录里找。
func findSession(id, dir string) *sessionFile {
	name := id + ".jsonl"
	check := func(projectDir, projectPath string) *sessionFile {
		p := filepath.Join(projectDir, name)
		fi, err := os.Stat(p)
		if err != nil || fi.Size() <= 0 {
			return nil
		}
		return &sessionFile{path: p, projectPath: projectPath, size: fi.Size()}
	}
	if dir == "" {
		root := projectsDir()
		names, err := readDirNames(root)
		if err != nil {
			return nil
		}
		for _, n := range names {
			if f := check(filepath.Join(root, n), ""); f != nil {
				return f
			}
		}
		return nil
	}
	real := realPath(dir)
	seen := map[string]bool{}
	for _, c := range candidatePaths(dir, real) {
		for _, d := range projectDirs(c) {
			if seen[foldPath(d)] {
				continue
			}
			seen[foldPath(d)] = true
			if f := check(d, c); f != nil {
				return f
			}
		}
	}
	for _, wt := range worktrees(real) {
		if wt == real {
			continue
		}
		for _, d := range projectDirs(wt) {
			if f := check(d, wt); f != nil {
				return f
			}
		}
	}
	return nil
}
