package claudesdk

import (
	"bytes"
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ListSessions：列出会话的概要，最近修改的在前。

// programmaticEntrypoints SDK 启动的会话的入口。
var programmaticEntrypoints = []string{"sdk-cli", "sdk-ts", "sdk-py"}

// listing 一个待读的会话文件。
type listing struct {
	id    string
	path  string
	mtime int64
	// projectPath 按目录列时会话所属的目录
	projectPath string
	// worktrees 按目录列且仓库有多个 worktree 时，这个仓库的全部路径
	worktrees []string
}

// ListSessions 列出会话：给了目录就是这个目录（和它所在仓库的其他 worktree）的会话，否则是全部会话。
func ListSessions(opts ListSessionsOptions) ([]SessionInfo, error) {
	paginated := opts.Limit > 0 || opts.Offset > 0
	withProgrammatic := opts.IncludeProgrammatic == nil || *opts.IncludeProgrammatic
	var all []listing
	if opts.Dir != "" {
		all = listingsForDir(opts.Dir, opts.IncludeWorktrees == nil || *opts.IncludeWorktrees, paginated)
	} else {
		root := projectsDir()
		entries, _ := readDirEntries(root)
		for _, e := range entries {
			if e.IsDir() {
				all = append(all, listingsIn(filepath.Join(root, e.Name()), paginated, "", nil)...)
			}
		}
	}
	out := []SessionInfo{}
	if !paginated {
		best := map[string]int{}
		for _, l := range all {
			info := describe(l, withProgrammatic)
			if info == nil {
				continue
			}
			if i, ok := best[info.SessionID]; !ok {
				best[info.SessionID] = len(out)
				out = append(out, *info)
			} else if info.LastModified > out[i].LastModified {
				out[i] = *info
			}
		}
		slices.SortStableFunc(out, func(a, b SessionInfo) int {
			if a.LastModified != b.LastModified {
				return cmp.Compare(b.LastModified, a.LastModified)
			}
			return strings.Compare(b.SessionID, a.SessionID)
		})
		return out, nil
	}
	slices.SortStableFunc(all, func(a, b listing) int {
		if a.mtime != b.mtime {
			return cmp.Compare(b.mtime, a.mtime)
		}
		return strings.Compare(b.id, a.id)
	})
	limit := opts.Limit
	seen := map[string]bool{}
	skipped := 0
	for _, l := range all {
		if limit > 0 && len(out) >= limit {
			break
		}
		info := describe(l, withProgrammatic)
		if info == nil || seen[info.SessionID] {
			continue
		}
		seen[info.SessionID] = true
		if skipped < opts.Offset {
			skipped++
			continue
		}
		out = append(out, *info)
	}
	return out, nil
}

// listingsForDir 一个目录要列的会话文件：它对应的项目目录；仓库有多个 worktree 时，再加上名字对得上各 worktree 的项目目录。
func listingsForDir(dir string, withWorktrees, paginated bool) []listing {
	real := realPath(dir)
	paths := candidatePaths(dir, real)
	var wts []string
	if withWorktrees {
		wts = worktrees(real)
	}
	if len(wts) <= 1 {
		return listingsForPaths(paths, paginated)
	}
	type worktree struct{ path, name, prefix string }
	var known []worktree
	for _, w := range wts {
		n := projectName(w)
		k := worktree{path: w, name: foldPath(n)}
		if len(n) > nameMax {
			k.prefix = k.name[:nameMax]
		}
		known = append(known, k)
	}
	slices.SortStableFunc(known, func(a, b worktree) int { return len(b.name) - len(a.name) })
	root := projectsDir()
	entries, err := readDirEntries(root)
	if err != nil {
		return listingsForPaths(paths, paginated)
	}
	own := append(slices.Clone(paths), wts...)
	var out []listing
	taken := map[string]bool{}
	for _, p := range paths {
		for _, d := range projectDirs(p) {
			key := foldPath(filepath.Base(d))
			if taken[key] {
				continue
			}
			taken[key] = true
			out = append(out, listingsIn(d, paginated, p, own)...)
		}
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		key := foldPath(e.Name())
		if taken[key] {
			continue
		}
		d := filepath.Join(root, e.Name())
		for _, w := range known {
			if key == w.name || w.prefix != "" && strings.HasPrefix(key, w.prefix+"-") && holdsSessionOf(d, w.path) {
				taken[key] = true
				out = append(out, listingsIn(d, paginated, w.path, own)...)
				break
			}
		}
	}
	return out
}

// listingsForPaths 几个路径对应的项目目录里的会话文件（同一项目目录只算一次）。
func listingsForPaths(paths []string, paginated bool) []listing {
	var out []listing
	seen := map[string]bool{}
	for _, p := range paths {
		for _, d := range projectDirs(p) {
			if !seen[foldPath(d)] {
				seen[foldPath(d)] = true
				out = append(out, listingsIn(d, paginated, p, nil)...)
			}
		}
	}
	return out
}

// listingsIn 项目目录里的会话文件（文件名是会话 id 的 .jsonl）；分页时顺带取修改时间。
func listingsIn(dir string, paginated bool, projectPath string, own []string) []listing {
	names, err := readDirNames(dir)
	if err != nil {
		return nil
	}
	var out []listing
	for _, n := range names {
		id, ok := strings.CutSuffix(n, ".jsonl")
		if !ok || !validSessionID(id) {
			continue
		}
		l := listing{id: id, path: filepath.Join(dir, n), projectPath: projectPath, worktrees: own}
		if paginated {
			fi, err := os.Stat(l.path)
			if err != nil {
				continue
			}
			l.mtime = fileMillis(fi)
		}
		out = append(out, l)
	}
	return out
}

// describe 读一个会话文件的概要；该隐藏的（程序启动的、已接续到别的会话的、其实属于别的目录的）为 nil。
func describe(l listing, withProgrammatic bool) *SessionInfo {
	ht := readHeadTail(l.path)
	if ht == nil {
		return nil
	}
	if !withProgrammatic && programmatic(ht) {
		return nil
	}
	if next := continuedIn(ht.tail); next != "" && hasMessages(filepath.Join(filepath.Dir(l.path), next+".jsonl")) {
		return nil
	}
	var sidecar string
	if _, ok := lastField(ht.tail, "customTitle", "custom-title", true); !ok {
		sidecar = sidecarTitle(l.path, l.id)
	}
	info := buildInfo(l.id, ht, l.projectPath, sidecar, readArchive(l.path, l.id))
	if info == nil {
		return nil
	}
	if cwd, ok := ht.recordedCwd(); ok && l.projectPath != "" && !insideAny(cwd, l.worktrees) && belongsElsewhere(cwd, l.projectPath) {
		return nil
	}
	if l.mtime != 0 {
		info.LastModified = l.mtime
	}
	return info
}

// programmatic 由 SDK、嵌套会话或守护进程启动的会话。
func programmatic(ht *headTail) bool {
	ep, ok := firstQuoted(ht.head, "entrypoint")
	if !ok {
		ep, ok = lastQuoted(ht.tail, "entrypoint")
	}
	if ok && ep != "" && slices.Contains(programmaticEntrypoints, ep) {
		return true
	}
	if i := strings.Index(ht.head, `"parentUuid":`); i >= 0 && nestedAt(ht.head, i) && nestedAt(ht.tail, strings.LastIndex(ht.tail, `"parentUuid":`)) {
		return true
	}
	line := ht.head
	for _, l := range strings.Split(ht.head, "\n") {
		if strings.Contains(l, `"parentUuid":`) {
			line = l
			break
		}
	}
	kind, _ := firstQuoted(line, "sessionKind")
	return kind == "daemon" || kind == "daemon-worker"
}

// nestedAt 从 at 起到行尾这段里，"userType": 之后有 "nestedSession":true。
func nestedAt(text string, at int) bool {
	rest := text[max(at, 0):]
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[:nl]
	}
	o := strings.LastIndex(rest, `"userType":`)
	return o >= 0 && strings.Contains(rest[o:], `"nestedSession":true`)
}

// continuedIn 会话结尾记着接续到的新会话 id；之后还有完整的回复或新的提问时不算。
func continuedIn(tail string) string {
	const mark = `"type":"continued-in"`
	if !strings.Contains(tail, mark) {
		return ""
	}
	end := len(tail)
	for {
		start := strings.LastIndexByte(tail[:end], '\n')
		line := tail[start+1 : end]
		isMark := strings.Contains(line, mark)
		isTurn := strings.Contains(line, `"type":"user"`) || strings.Contains(line, `"type":"assistant"`)
		if (isMark || isTurn) && json.Valid([]byte(line)) {
			if isMark {
				var v struct {
					Type jsString `json:"type"`
					Next jsString `json:"continuedInSessionId"`
				}
				if jsObject([]byte(line)) && json.Unmarshal([]byte(line), &v) == nil && v.Type.str() == "continued-in" && v.Next.ok {
					if validSessionID(v.Next.s) {
						return v.Next.s
					}
					return ""
				}
			}
			if isTurn && finishedTurn([]byte(line)) {
				return ""
			}
		}
		if start < 0 {
			return ""
		}
		end = start
	}
}

// finishedTurn 一行是正常结束的 Agent 回复，或者是一句提问。
func finishedTurn(line []byte) bool {
	if !jsObject(line) {
		return false
	}
	var a struct {
		Type              jsString        `json:"type"`
		IsAPIErrorMessage json.RawMessage `json:"isApiErrorMessage"`
		Message           json.RawMessage `json:"message"`
	}
	if json.Unmarshal(line, &a) != nil {
		return false
	}
	if a.Type.str() == "assistant" {
		apiErrOK := a.IsAPIErrorMessage == nil || string(a.IsAPIErrorMessage) == "true" || string(a.IsAPIErrorMessage) == "false"
		var m struct {
			StopReason json.RawMessage `json:"stop_reason"`
		}
		msgOK := a.Message == nil || jsObject(a.Message) && json.Unmarshal(a.Message, &m) == nil
		stopOK := m.StopReason == nil || string(m.StopReason) == "null" || m.StopReason[0] == '"'
		if apiErrOK && msgOK && stopOK {
			return string(a.IsAPIErrorMessage) != "true" && m.StopReason != nil && m.StopReason[0] == '"'
		}
	}
	var r promptRow
	if json.Unmarshal(line, &r) != nil {
		return false
	}
	fallback := ""
	_, ok := promptOf(&r, &fallback)
	return ok
}

// hasMessages 会话文件里有没有对话记录（看有没有 "parentUuid":，大文件最多看前 16 MiB）。
func hasMessages(path string) bool {
	ht := readHeadTail(path)
	if ht == nil {
		return false
	}
	const mark = `"parentUuid":`
	if strings.Contains(ht.head, mark) || strings.Contains(ht.tail, mark) {
		return true
	}
	if ht.size <= headTailSize {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	buf := make([]byte, readChunk+len(mark))
	keep, read := 0, 0
	for read < 16*1024*1024 {
		n, _ := f.ReadAt(buf[keep:keep+readChunk], int64(read))
		if n == 0 {
			return false
		}
		if bytes.Contains(buf[:keep+n], []byte(mark)) {
			return true
		}
		total := keep + n
		keep = min(len(mark), total)
		copy(buf, buf[total-keep:total])
		read += n
	}
	return true
}

// insideAny 路径在不在这些目录（含其下）里。
func insideAny(p string, dirs []string) bool {
	if dirs == nil {
		return false
	}
	norm := func(s string) string {
		s = strings.ReplaceAll(s, `\`, "/")
		if caseInsensitiveCompare {
			s = strings.ToLower(s)
		}
		return s
	}
	target := norm(p)
	for _, d := range dirs {
		base := norm(d)
		if !strings.HasSuffix(base, "/") {
			base += "/"
		}
		if target == norm(d) || strings.HasPrefix(target, base) {
			return true
		}
	}
	return false
}

// belongsElsewhere 会话记的目录和要列的目录名字相同（目录名规则下撞名）但其实是两个不同的目录。
func belongsElsewhere(cwd, projectPath string) bool {
	if !nameCollision(cwd, projectPath) || remotePath(cwd) || remotePath(projectPath) {
		return false
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return false
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return false
	}
	return nameCollision(real, realPath(projectPath))
}

// nameCollision 两个路径算出的项目目录名相同、路径本身不同。
func nameCollision(a, b string) bool {
	fold := func(s string) string {
		if caseInsensitiveCompare {
			return strings.ToLower(s)
		}
		return s
	}
	if fold(sanitizeName(a)) != fold(sanitizeName(b)) {
		return false
	}
	return fold(strings.ReplaceAll(a, `\`, "/")) != fold(strings.ReplaceAll(b, `\`, "/"))
}

// remotePath 网络路径（不去解析它的真实位置）。
func remotePath(p string) bool {
	return strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//")
}
