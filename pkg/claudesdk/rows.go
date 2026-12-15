package claudesdk

import (
	"encoding/json"
	"regexp"
	"strings"
)

// 链上记录的整理：跑完的本地命令打上标记，送到了的排队消息（queued_command 附件）换成用户消息。

// interruptionPrefixes 打断、未完成调用等提示的开头；用户消息只是这些提示时算作回复的一部分，不算新的提问。
var interruptionPrefixes = []string{
	"[Request interrupted by user]",
	"[Request interrupted: the session ended before this agent finished. Nobody asked it to stop.]",
	"[This turn ended before it finished.]",
	"[Agent call interrupted: the process running this conversation stopped before this agent finished, so it returned no result. Nobody asked it to stop.]",
	"[Request interrupted by user for tool use]",
	"[Tool call did not complete: the turn was ended to deliver the message that follows. Nothing refused it; re-run it if still needed.]",
	"[Tool call interrupted: the session ended before this call's result was recorded, so its outcome is unknown. Check whether it took effect before relying on it or running it again.]",
	"[Tool call result not in this copy: this session was copied from another session before that session recorded this call's result. The call may have finished there, may still be running there, or may never have run. Check whether it took effect before relying on it or running it again.]",
	"The user doesn't want to take this action right now. STOP what you are doing and wait for the user to tell you how to proceed.",
	"[Tool call skipped: the turn was stopped before this call ran, by the check whose denial is on another call in this batch. Nothing refused this call and it had no effects; re-run it if still needed.]",
	"[Tool call skipped: the turn ended to deliver the message that follows before this call ran. Nothing refused it; re-run it if still needed.]",
}

var pluginNamePattern = regexp.MustCompile(`^[\w.@:-]{1,40}$`)

// commandMark 本地命令那几条用户消息的种类。
type commandMark int

const (
	markNone commandMark = iota
	markRecord
	markOutput
	markCaveat
)

// contentString 消息内容是字符串时的内容。
func (m *message) contentString() (string, bool) {
	if !m.object || len(m.content) == 0 || m.content[0] != '"' {
		return "", false
	}
	var s string
	return s, json.Unmarshal(m.content, &s) == nil
}

// commandMarkOf 用户消息最后一段文字的开头说明它是本地命令的输入、输出还是提醒。
func commandMarkOf(e *entry) commandMark {
	if e.PromptSource.set {
		return markNone
	}
	var text string
	if s, ok := e.msg.contentString(); ok {
		text = s
	} else if e.msg.isArray {
		found := false
		for i := len(e.msg.blocks) - 1; i >= 0; i-- {
			if b := e.msg.blocks[i]; b.object && b.Type.str() == "text" {
				text, found = b.Text.s, b.Text.ok
				break
			}
		}
		if !found {
			return markNone
		}
	} else {
		return markNone
	}
	switch {
	case strings.HasPrefix(text, "<command-name>"):
		return markRecord
	case strings.HasPrefix(text, "<local-command-stdout>"), strings.HasPrefix(text, "<local-command-stderr>"):
		return markOutput
	case strings.HasPrefix(text, "<local-command-caveat>"):
		return markCaveat
	}
	return markNone
}

// interruption 用户消息只是打断或未完成调用的提示。
func interruption(e *entry) bool {
	if !e.is("user") {
		return false
	}
	if s, ok := e.msg.contentString(); ok {
		return hasInterruptionPrefix(s)
	}
	if !e.msg.isArray || len(e.msg.blocks) == 0 {
		return false
	}
	for _, b := range e.msg.blocks {
		var text jsString
		switch {
		case b.object && b.Type.str() == "text":
			text = b.Text
		case b.object && b.Type.str() == "tool_result" && b.IsError.isTrue:
			text = b.Content
		}
		if !text.ok || !hasInterruptionPrefix(text.s) {
			return false
		}
	}
	return true
}

func hasInterruptionPrefix(s string) bool {
	for _, p := range interruptionPrefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// completedCommands 跑完的本地命令：提醒之后紧跟的命令输入和它的输出（下标）。
func completedCommands(rows []*entry) map[int]bool {
	done := map[int]bool{}
	for i, r := range rows {
		if !r.is("user") || !r.IsMeta.truthy || commandMarkOf(r) != markCaveat {
			continue
		}
		recorded := false
		for j := i + 1; j < len(rows); j++ {
			n := rows[j]
			if n.is("assistant") {
				break
			}
			if !n.is("user") || n.IsMeta.truthy {
				continue
			}
			m := commandMarkOf(n)
			if m == markRecord && !recorded {
				recorded = true
			} else if m != markOutput || !recorded {
				break
			}
			done[j] = true
		}
	}
	return done
}

// repliedAfter 每条记录之后最先出现的是回复（Agent 消息、工具结果、打断提示）还是新的提问；是回复时为真。
func repliedAfter(rows []*entry, completed map[int]bool) []bool {
	out := make([]bool, len(rows))
	replied := false
	for i := len(rows) - 1; i >= 0; i-- {
		out[i] = replied
		r := rows[i]
		switch {
		case r.is("assistant") || r.toolResultRow() || interruption(r):
			replied = true
		case r.is("user") && !r.IsMeta.truthy && !r.IsCompactSummary.truthy && !completed[i]:
			replied = false
		}
	}
	return out
}

// extraOrigin 元信息消息里仍要显示的来源（频道、旁观者、Slack、语音通话、其他会话）。
func extraOrigin(raw json.RawMessage) bool {
	switch originKind(raw) {
	case "channel", "observer", "observer-activity", "slack-ping", "voice-call", "peer":
		return true
	}
	return false
}

// settleRows 整理链上的记录：keepMeta 时元信息的排队消息也转；trailing 是挂在末尾之后的排队消息；delivered 是送达账。
func settleRows(rows []*entry, keepMeta bool, trailing map[string]bool, delivered map[string]int) []*entry {
	completed := completedCommands(rows)
	replied := repliedAfter(rows, completed)
	known := deliveredRows(rows, delivered)
	taken := make(map[string]bool, len(rows))
	for _, r := range rows {
		taken[r.uuid()] = true
	}
	out := make([]*entry, len(rows))
	for i, r := range rows {
		if completed[i] {
			c := *r
			c.completedCommand = true
			out[i] = &c
			continue
		}
		arrived, ok := known[i]
		if !ok {
			arrived = replied[i] || trailing[r.uuid()]
		}
		out[i] = r
		if arrived {
			if u := queuedAsUser(r, keepMeta, taken); u != nil {
				out[i] = u
			}
		}
	}
	return out
}

// queuedAsUser 把送达的排队附件换成一条用户消息；不该换时为 nil。
func queuedAsUser(r *entry, keepMeta bool, taken map[string]bool) *entry {
	if !r.is("attachment") || !r.queuedCommand() {
		return nil
	}
	a := &r.att
	var origin json.RawMessage
	if validOrigin(a.Origin) {
		origin = a.Origin
	}
	if a.IsMeta.truthy && !keepMeta && !extraOrigin(origin) {
		return nil
	}
	if !(len(a.Prompt) > 0 && a.Prompt[0] == '"') && !jsArray(a.Prompt) {
		return nil
	}
	if forwardedIntent(a.ForwardedIntent) {
		return nil
	}
	id := r.uuid()
	if a.SourceUUID.nonEmpty() {
		id = a.SourceUUID.s
	}
	if id != r.uuid() && taken[id] {
		return nil
	}
	taken[id] = true
	content := pluginPrompt(a.Prompt, origin)
	msg, _ := json.Marshal(struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}{"user", content})
	u := &entry{
		Type: jsString{s: "user", ok: true, set: true}, UUID: jsString{s: id, ok: true, set: true},
		ParentUUID: r.ParentUUID, SessionID: r.SessionID, Timestamp: r.Timestamp,
		Message: msg, msg: decodeMessage(msg),
		IsMeta:      jsFlag{truthy: a.IsMeta.truthy, isTrue: a.IsMeta.truthy},
		IsSidechain: r.IsSidechain, TeamName: r.TeamName,
		ResultEndsInWaitingNote: jsFlag{truthy: a.ResultEndsInWaitingNote.isTrue, isTrue: a.ResultEndsInWaitingNote.isTrue},
		queued:                  true,
	}
	if o := commandOrigin(origin, a.CommandMode, a.RunID); o != nil {
		u.Origin = o
	}
	return u
}

// forwardedIntent 转交过来的意图（带 lineage），这种排队消息不换成用户消息。
func forwardedIntent(raw json.RawMessage) bool {
	if !jsObject(raw) {
		return false
	}
	var v map[string]json.RawMessage
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	s, ok := stringField(v, "lineage")
	return ok && s != ""
}

// pluginPrompt 插件在 Agent 干活时发的文字消息，包上说明它来自哪个插件。
func pluginPrompt(prompt, origin json.RawMessage) json.RawMessage {
	if originKind(origin) != "plugin" || len(prompt) == 0 || prompt[0] != '"' {
		return prompt
	}
	var o map[string]json.RawMessage
	_ = json.Unmarshal(origin, &o)
	if string(o["asUser"]) == "true" {
		return prompt
	}
	var text string
	_ = json.Unmarshal(prompt, &text)
	name, ok := stringField(o, "name")
	if !ok || !pluginNamePattern.MatchString(name) {
		name = "unnamed"
	}
	b, _ := json.Marshal("The " + name + " plugin sent a message while you were working:\n" + text +
		"\n\nThis is how Claude Code surfaces prompts a plugin submits mid-turn — within the running turn, often alongside the next tool result. " +
		"Address the message above as you continue this turn.")
	return b
}

// commandOrigin 排队消息的来源；后台任务通知没写来源时补上，并带上任务的 runId。
func commandOrigin(origin json.RawMessage, mode, runID jsString) json.RawMessage {
	var o json.RawMessage
	if origin != nil {
		o = normalizeOrigin(origin)
	} else if mode.str() == "task-notification" {
		o = json.RawMessage(`{"kind":"task-notification"}`)
	}
	if o == nil || !runID.ok || !runIDPattern.MatchString(runID.s) || originKind(o) != "task-notification" {
		return o
	}
	var v map[string]json.RawMessage
	_ = json.Unmarshal(o, &v)
	if _, has := v["runId"]; has {
		return o
	}
	v["runId"], _ = json.Marshal(runID.s)
	b, _ := json.Marshal(v)
	return b
}
