package claudesdk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// 子 Agent 的记录：会话目录下 subagents/（含其下各层目录）里的 agent-<id>.jsonl，旁边的 agent-<id>.meta.json 记着启动它的工具调用。

var agentIDPattern = regexp.MustCompile(`^[\w-]{1,128}$`)

// subagentFile 一个子 Agent 的记录文件。
type subagentFile struct {
	id   string
	path string
}

// subagentFiles 会话的全部子 Agent 记录文件，按目录里的顺序深度优先。
func subagentFiles(sessionID, dir string) []subagentFile {
	f := findSession(sessionID, dir)
	if f == nil {
		return nil
	}
	var files []subagentFile
	var walk func(string)
	walk = func(d string) {
		entries, err := readDirEntries(d)
		if err != nil {
			return
		}
		for _, e := range entries {
			name := e.Name()
			switch {
			case e.Type().IsRegular() && strings.HasPrefix(name, "agent-") && strings.HasSuffix(name, ".jsonl"):
				files = append(files, subagentFile{id: jsIDSlice(name), path: filepath.Join(d, name)})
			case e.IsDir():
				walk(filepath.Join(d, name))
			}
		}
	}
	walk(filepath.Join(strings.TrimSuffix(f.path, ".jsonl"), "subagents"))
	return files
}

// jsIDSlice 文件名 agent-<id>.jsonl 去掉前缀和后缀（前后缀重叠时与 JS 的 slice(6, -6) 一样得到空）。
func jsIDSlice(name string) string {
	if len(name) <= 12 {
		return ""
	}
	return name[6 : len(name)-6]
}

// ListSubagents 会话里子 Agent 的 id。
func ListSubagents(sessionID string, opts SessionOptions) ([]string, error) {
	ids := []string{}
	if !validSessionID(sessionID) {
		return ids, nil
	}
	for _, f := range subagentFiles(sessionID, opts.Dir) {
		ids = append(ids, f.id)
	}
	return ids, nil
}

// GetSubagentMessages 读一个子 Agent 的消息（含元信息消息），按时间先后。
func GetSubagentMessages(sessionID, agentID string, opts GetSessionMessagesOptions) ([]SessionMessage, error) {
	out := []SessionMessage{}
	if !validSessionID(sessionID) || agentID == "" {
		return out, nil
	}
	var path string
	for _, f := range subagentFiles(sessionID, opts.Dir) {
		if f.id == agentID {
			path = f.path
			break
		}
	}
	if path == "" {
		return out, nil
	}
	buf, err := os.ReadFile(path)
	if err != nil || len(buf) == 0 {
		return out, nil
	}
	toolUseID, parentAgentID := subagentMeta(path)
	t := parseTranscript(buf, subagentKinds)
	for _, e := range settleRows(subagentChain(t.entries), true, nil, nil) {
		if e.conversational() {
			out = append(out, toMessage(e, toolUseID, parentAgentID))
		}
	}
	return page(out, opts.Limit, opts.Offset), nil
}

// subagentMeta 启动子 Agent 的工具调用 id，以及启动它的上一级子 Agent 的 id（由主对话启动时为 nil）。
func subagentMeta(path string) (toolUseID, parentAgentID *string) {
	b, err := os.ReadFile(strings.TrimSuffix(path, ".jsonl") + ".meta.json")
	if err != nil || !jsObject(b) {
		return nil, nil
	}
	var m struct {
		ToolUseID     jsString `json:"toolUseId"`
		ParentAgentID jsString `json:"parentAgentId"`
	}
	if json.Unmarshal(b, &m) != nil {
		return nil, nil
	}
	if m.ToolUseID.ok && runIDPattern.MatchString(m.ToolUseID.s) {
		toolUseID = &m.ToolUseID.s
	}
	if p := m.ParentAgentID; p.ok && agentIDPattern.MatchString(p.s) && strings.ToLower(p.s) != "model-calls" {
		parentAgentID = &p.s
	}
	return toolUseID, parentAgentID
}
