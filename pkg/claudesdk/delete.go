package claudesdk

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// DeleteSession：删掉会话记录文件和同名的会话目录（子 Agent 记录、标题等），并在配置目录 state/deleted-transcripts 里记下删过，
// 目录没删干净时再调一次会接着删。

// DeleteSession 删除一个会话；找不到时报错。
func DeleteSession(sessionID string, opts SessionOptions) error {
	if !validSessionID(sessionID) {
		return fmt.Errorf("Invalid sessionId: %s", sessionID)
	}
	dirs := deletionDirs(opts.Dir)
	deleted := false
	for _, d := range dirs {
		removeSupersededCopies(d, sessionID)
		file := filepath.Join(d, sessionID+".jsonl")
		fi, err := os.Stat(file)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
				continue
			}
			return err
		}
		if fi.Size() == 0 {
			continue
		}
		recordDeletion(file)
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := removeTree(filepath.Join(d, sessionID)); err != nil {
			return err
		}
		deleted = true
		break
	}
	var leftovers []string
	if !deleted {
		for _, d := range dirs {
			if deletionRecorded(filepath.Join(d, sessionID+".jsonl")) {
				leftovers = appendUnique(leftovers, filepath.Join(d, sessionID))
			}
		}
	}
	if deleted || len(leftovers) > 0 {
		for _, p := range sessionLeftovers(sessionID, dirs) {
			leftovers = appendUnique(leftovers, p)
		}
	}
	for _, p := range leftovers {
		project := filepath.Dir(p)
		if !plainEntry(filepath.Dir(project)) || !plainEntry(project) {
			continue
		}
		root, err1 := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(project)))
		real, err2 := filepath.EvalSymlinks(project)
		if err1 != nil || err2 != nil || filepath.Dir(filepath.Dir(real)) != root {
			continue
		}
		state, err := removeEntry(p)
		if err != nil {
			return err
		}
		if state == entryNotEmpty {
			if err := removeTree(p); err != nil {
				return err
			}
		}
		deleted = deleted || state != entryAbsent
	}
	if deleted {
		return nil
	}
	if opts.Dir != "" {
		return notFoundError(fmt.Sprintf("Session %s not found in project directory for %s", sessionID, opts.Dir))
	}
	return notFoundError(fmt.Sprintf("Session %s not found in any project directory", sessionID))
}

// ErrSessionNotFound 要删的会话不在（errors.Is 认它；错误文字和官方抛出的一样）。
var ErrSessionNotFound = errors.New("session not found")

type notFoundError string

func (e notFoundError) Error() string        { return string(e) }
func (e notFoundError) Is(target error) bool { return target == ErrSessionNotFound }

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// deletionDirs 要找的项目目录：给了目录就是它和它所在仓库其他 worktree 的项目目录，否则是全部项目目录。
func deletionDirs(dir string) []string {
	if dir != "" {
		real := realPath(dir)
		dirs := projectDirs(real)
		for _, wt := range worktrees(real) {
			if wt != real {
				dirs = append(dirs, projectDirs(wt)...)
			}
		}
		return dirs
	}
	root := projectsDir()
	entries, err := readDirEntries(root)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			dirs = append(dirs, filepath.Join(root, e.Name()))
		}
	}
	return dirs
}

// removeSupersededCopies 删掉被替换下来的会话文件副本（<id>.jsonl.superseded-rc-*）。
func removeSupersededCopies(dir, id string) {
	names, _ := readDirNames(dir)
	for _, n := range names {
		if strings.HasPrefix(n, id+".jsonl.superseded-rc-") {
			_ = os.Remove(filepath.Join(dir, n))
		}
	}
}

// sessionLeftovers 删掉记录文件后项目目录里还剩的会话目录（<id>、<id>.superseded-N）；别处还有这个会话的记录文件时不动。
func sessionLeftovers(id string, dirs []string) []string {
	names, err := readDirNames(projectsDir())
	if err != nil {
		return nil
	}
	leftover := regexp.MustCompile(`^` + regexp.QuoteMeta(id) + `(\.superseded-\d+)?$`)
	transcript := regexp.MustCompile(`(?i)^` + regexp.QuoteMeta(id) + `\..*jsonl`)
	own := map[string]bool{}
	all := []string{}
	for _, d := range dirs {
		if !own[d] {
			own[d] = true
			all = append(all, d)
		}
	}
	seen := map[string]bool{}
	for _, d := range all {
		seen[d] = true
	}
	for _, n := range names {
		if d := filepath.Join(projectsDir(), n); !seen[d] {
			seen[d] = true
			all = append(all, d)
		}
	}
	var found []string
	for _, d := range all {
		if !own[d] && len(found) == 0 {
			break
		}
		var entries []string
		if fi, err := os.Stat(d); err != nil || fi.IsDir() {
			if entries, err = readDirNames(d); err != nil {
				return nil
			}
		}
		for _, n := range entries {
			if transcript.MatchString(n) {
				return nil
			}
		}
		if own[d] {
			for _, n := range entries {
				if leftover.MatchString(n) {
					found = append(found, filepath.Join(d, n))
				}
			}
		}
	}
	return found
}

// deletionMarkerDir 删除记录放在哪。
func deletionMarkerDir() string { return filepath.Join(ConfigDir(), "state", "deleted-transcripts") }

func markerName(s string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(s)))
	return hex.EncodeToString(sum[:])
}

// dirMarker 按“项目目录名/文件名”记的删除记录。
func dirMarker(file string) string {
	return filepath.Join(deletionMarkerDir(), markerName(filepath.Base(filepath.Dir(file))+"/"+filepath.Base(file)))
}

// recordDeletion 记下要删的会话文件（项目目录是链接时，按真实目录也记一份）。
func recordDeletion(file string) {
	paths := []string{file}
	dir := filepath.Dir(file)
	if real, err := filepath.EvalSymlinks(dir); err == nil && filepath.Base(real) != filepath.Base(dir) {
		paths = append(paths, filepath.Join(real, filepath.Base(file)))
	}
	_ = os.MkdirAll(deletionMarkerDir(), 0o700)
	now := time.Now()
	for _, p := range paths {
		for _, m := range []string{dirMarker(p), filepath.Join(deletionMarkerDir(), markerName(filepath.Base(p)))} {
			if f, err := os.OpenFile(m, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600); err == nil {
				f.Close()
			}
			_ = os.Chtimes(m, now, now)
		}
	}
}

// deletionRecorded 这个会话文件是否删过。
func deletionRecorded(file string) bool {
	_, err := os.Stat(dirMarker(file))
	return err == nil
}

// plainEntry 存在且不是链接。
func plainEntry(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0
}

// entryState 删一项的结果。
type entryState int

const (
	entryRemoved entryState = iota
	entryAbsent
	entryNotEmpty
)

// removeEntry 删一个文件或空目录；目录不空时不删。
func removeEntry(p string) (entryState, error) {
	fi, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return entryAbsent, nil
		}
		return 0, err
	}
	if err := os.Remove(p); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return entryAbsent, nil
		}
		if fi.IsDir() {
			return entryNotEmpty, nil
		}
		return 0, err
	}
	return entryRemoved, nil
}

// removeTree 删掉整个目录（不跟进链接，链接只删链接本身）。
func removeTree(p string) error {
	fi, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if fi.IsDir() && fi.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 {
		entries, err := readDirNames(p)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		for _, n := range entries {
			if err := removeTree(filepath.Join(p, n)); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
