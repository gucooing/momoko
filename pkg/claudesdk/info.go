package claudesdk

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 会话概要：只读会话文件开头和结尾各 64 KiB，从中找标题、第一句提问、分支、工作目录、标签等。

// headTailSize 读会话文件开头、结尾各多少字节。
const headTailSize = 64 * 1024

// headTail 会话文件的开头和结尾。
type headTail struct {
	head, tail string
	mtime      int64
	size       int64
}

// readHeadTail 读会话文件的开头和结尾；不是普通文件、读不了或为空时为 nil。
func readHeadTail(path string) *headTail {
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	buf := make([]byte, headTailSize)
	n, _ := io.ReadFull(io.NewSectionReader(f, 0, headTailSize), buf)
	if n == 0 {
		return nil
	}
	ht := &headTail{head: string(buf[:n]), mtime: fileMillis(fi), size: fi.Size()}
	ht.tail = ht.head
	if off := fi.Size() - headTailSize; off > 0 {
		m, _ := io.ReadFull(io.NewSectionReader(f, off, headTailSize), buf)
		ht.tail = string(buf[:m])
	}
	return ht
}

// fileMillis 文件修改时间，毫秒（四舍五入，与 Node 的 stat 一致）。
func fileMillis(fi os.FileInfo) int64 { return (fi.ModTime().UnixNano() + 500_000) / 1_000_000 }

// recordedCwd 会话记下的工作目录：搬过家的用新目录，否则用开头第一条带 cwd 的记录。
func (ht *headTail) recordedCwd() (string, bool) {
	if v, ok := lastField(ht.tail, "relocatedCwd", "relocated", false); ok {
		return v, true
	}
	return firstParsedField(ht.head, "cwd")
}

// parseField 把一行当 JSON 解析，取顶层的字符串字段（typ 不为空时要求 type 相同）；failed 表示这行不是合法 JSON。
func parseField(line, key, typ string) (value string, ok, failed bool) {
	b := []byte(line)
	if !json.Valid(b) {
		return "", false, true
	}
	var obj map[string]json.RawMessage
	if !jsObject(b) || json.Unmarshal(b, &obj) != nil {
		return "", false, false
	}
	if typ != "" {
		var t jsString
		if raw, has := obj["type"]; !has || json.Unmarshal(raw, &t) != nil || !t.ok || t.s != typ {
			return "", false, false
		}
	}
	var v jsString
	if raw, has := obj[key]; has && json.Unmarshal(raw, &v) == nil && v.ok {
		return v.s, true, false
	}
	return "", false, false
}

// lastField 从后往前找第一行含 "key": 的记录，取它顶层的字符串字段。typ 不为空时只看这种记录；
// lenient 时一行解析不了就从最后一个 {"type":"<typ>" 处再试（行首被截断或两条记录挤在一行）。
func lastField(text, key, typ string, lenient bool) (string, bool) {
	keyPat := `"` + key + `":`
	var typePats []string
	if typ != "" {
		typePats = []string{`"type":"` + typ + `"`}
		if lenient {
			typePats = append(typePats, `"type": "`+typ+`"`)
		}
	}
	end := len(text)
	for {
		start := strings.LastIndexByte(text[:end], '\n')
		line := text[start+1 : end]
		if strings.Contains(line, keyPat) && (typePats == nil || containsAny(line, typePats)) {
			v, ok, failed := parseField(line, key, typ)
			if failed && lenient {
				if i := strings.LastIndex(line, "{"+typePats[0]); i > 0 && !strings.ContainsRune(":,[", rune(line[i-1])) {
					v, ok, _ = parseField(line[i:], key, typ)
				}
			}
			if ok {
				return v, true
			}
		}
		if start < 0 {
			return "", false
		}
		end = start
	}
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// firstParsedField 从前往后第一行含 "key": 且顶层字段是字符串的记录里的值。
func firstParsedField(text, key string) (string, bool) {
	keyPat := `"` + key + `":`
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, keyPat) {
			continue
		}
		if v, ok, _ := parseField(line, key, ""); ok {
			return v, true
		}
	}
	return "", false
}

// quotedValueAt 从字符串值的开头扫到没转义的引号，返回中间的原文。
func quotedValueAt(text string, start int) (string, int, bool) {
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '"':
			return text[start:i], i, true
		}
	}
	return "", len(text), false
}

// firstQuoted 文本里第一处 "key":"…"（也认冒号后有空格的写法）的值，不解析整行。
func firstQuoted(text, key string) (string, bool) {
	for _, pat := range []string{`"` + key + `":"`, `"` + key + `": "`} {
		i := strings.Index(text, pat)
		if i < 0 {
			continue
		}
		if v, _, ok := quotedValueAt(text, i+len(pat)); ok {
			return jsonString(v), true
		}
	}
	return "", false
}

// lastQuoted 文本里最后一处 "key":"…"（也认冒号后有空格的写法）的值，不解析整行。
func lastQuoted(text, key string) (string, bool) {
	best, bestAt := "", -1
	for _, pat := range []string{`"` + key + `":"`, `"` + key + `": "`} {
		for from := 0; ; {
			i := strings.Index(text[from:], pat)
			if i < 0 {
				break
			}
			i += from
			v, end, ok := quotedValueAt(text, i+len(pat))
			if ok && i > bestAt {
				best, bestAt = v, i
			}
			from = end + 1
			if from >= len(text) {
				break
			}
		}
	}
	if bestAt < 0 {
		return "", false
	}
	return jsonString(best), true
}

// parseJSDate 按 JS 的 Date.parse 解析 ISO 时间，得到毫秒。
func parseJSDate(s string) (int64, bool) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli(), true
		}
	}
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.UnixMilli(), true
		}
	}
	return 0, false
}

// sidecarTitle 会话目录里 custom-title.json 记的标题（清理过的）。
func sidecarTitle(file, id string) string {
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), id, "custom-title.json"))
	if err != nil {
		return ""
	}
	var v struct {
		CustomTitle *jsString `json:"customTitle"`
	}
	if !jsObject(b) || json.Unmarshal(b, &v) != nil || v.CustomTitle == nil || !v.CustomTitle.ok {
		return ""
	}
	return cleanTitle(v.CustomTitle.s)
}

// archiveRecord 会话目录里 archived.json 记的归档状态。
type archiveRecord struct {
	archived bool
	atMs     int64
	atOK     bool
}

// readArchive 读归档记录；没有或格式不对时为 nil。
func readArchive(file, id string) *archiveRecord {
	f, err := os.Open(filepath.Join(filepath.Dir(file), id, "archived.json"))
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(b) > 4096 || !jsObject(b) {
		return nil
	}
	var v struct {
		Archived *bool   `json:"archived"`
		At       *string `json:"at"`
	}
	if json.Unmarshal(b, &v) != nil || v.Archived == nil || v.At == nil {
		return nil
	}
	at, err := time.Parse(time.RFC3339Nano, *v.At)
	if err != nil {
		return nil
	}
	return &archiveRecord{archived: *v.Archived, atMs: at.UnixMilli(), atOK: true}
}

// archivedState 会话的归档状态：没归档过为 nil；归档后又发过提问的算已取消归档。
func archivedState(rec *archiveRecord, ht *headTail) *bool {
	if rec == nil {
		return nil
	}
	v := rec.archived
	if v {
		v = !(promptSentAfter(ht.tail, rec.atMs) || ht.head != ht.tail && promptSentAfter(ht.head, rec.atMs))
	}
	return &v
}

// buildInfo 从开头结尾拼出会话概要；是子 Agent 的会话或找不到可显示的标题时为 nil。
func buildInfo(id string, ht *headTail, projectPath string, sidecar string, rec *archiveRecord) *SessionInfo {
	firstLine, _, _ := strings.Cut(ht.head, "\n")
	if strings.Contains(firstLine, `"isSidechain":true`) || strings.Contains(firstLine, `"isSidechain": true`) {
		return nil
	}
	title := firstNonEmpty(
		func() string { v, _ := lastField(ht.tail, "customTitle", "custom-title", true); return v },
		func() string { return sidecar },
		func() string { v, _ := lastField(ht.head, "customTitle", "custom-title", true); return v },
		func() string { v, _ := lastField(ht.tail, "aiTitle", "ai-title", true); return v },
		func() string { v, _ := lastField(ht.head, "aiTitle", "ai-title", true); return v },
	)
	first := firstPrompt(ht.head)
	info := &SessionInfo{SessionID: id, LastModified: ht.mtime, FileSize: ht.size, CustomTitle: title, FirstPrompt: first}
	if ts, ok := firstQuoted(ht.head, "timestamp"); ok {
		if ms, ok := parseJSDate(ts); ok {
			info.CreatedAt = &ms
		}
	}
	info.Summary = firstNonEmpty(
		func() string { return title },
		func() string { v, _ := lastField(ht.tail, "lastPrompt", "", false); return v },
		func() string { v, _ := lastField(ht.tail, "summary", "", false); return v },
		func() string { return first },
		func() string { return mediaPrompt(ht.head) },
		func() string { return crossSessionPrompt(ht.head) },
	)
	if info.Summary == "" {
		return nil
	}
	info.GitBranch = firstNonEmpty(
		func() string { v, _ := lastQuoted(ht.tail, "gitBranch"); return v },
		func() string { v, _ := firstQuoted(ht.head, "gitBranch"); return v },
	)
	info.Cwd = firstNonEmpty(
		func() string { v, _ := lastField(ht.tail, "relocatedCwd", "relocated", false); return v },
		func() string { v, _ := firstQuoted(ht.head, "cwd"); return v },
		func() string { return projectPath },
	)
	info.Tag, _ = lastField(ht.tail, "tag", "tag", true)
	info.Archived = archivedState(rec, ht)
	return info
}

// firstNonEmpty 依次取值，返回第一个不为空的。
func firstNonEmpty(fs ...func() string) string {
	for _, f := range fs {
		if v := f(); v != "" {
			return v
		}
	}
	return ""
}

// GetSessionInfo 读一个会话的概要；找不到、是子 Agent 的会话或没有可显示的标题时为 nil。
func GetSessionInfo(sessionID string, opts SessionOptions) (*SessionInfo, error) {
	if !validSessionID(sessionID) {
		return nil, nil
	}
	f := findSession(sessionID, opts.Dir)
	if f == nil {
		return nil, nil
	}
	ht := readHeadTail(f.path)
	if ht == nil {
		return nil, nil
	}
	var sidecar string
	if _, ok := lastField(ht.tail, "customTitle", "custom-title", true); !ok {
		sidecar = sidecarTitle(f.path, sessionID)
	}
	return buildInfo(sessionID, ht, f.projectPath, sidecar, readArchive(f.path, sessionID)), nil
}
