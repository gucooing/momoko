package claudesdk

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
)

// 记录转成对外的 SessionMessage：带上工具结果的附加说明、来源等，按 offset、limit 取一段。

var (
	runIDPattern     = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
	allowRuleTool    = regexp.MustCompile(`^[\w-]{1,128}$`)
	denialKinds      = []string{"user-rejected", "permission-rule", "automode-blocked", "automode-unavailable", "automode-parsing-error", "interrupted", "cancelled"}
	callEndings      = []string{"not_started", "refused", "stopped_before_run", "stopped_during_run", "task_stopped", "target_unavailable"}
	fileRefusals     = []string{"changed_since_read", "not_read", "text_not_found", "text_repeated", "no_change", "file_not_found", "folder_not_found", "path_not_found", "too_large", "part_too_large", "is_folder", "not_text"}
	checkFailures    = []string{"timed_out", "rate_limited", "overloaded", "server_error", "connection_failed", "response_ended", "other"}
	removalRisks     = []string{"top_folder", "working_folder", "variable_target", "command_output", "unknown_target", "unread_command"}
	inputSources     = []string{"mod", "settings-hook", "permission-answer"}
	automodeDenials  = []string{"automode-blocked", "automode-unavailable", "automode-parsing-error"}
	forClaudeMaxSize = 16
)

// normalizeOrigin 消息来源：后台任务通知只留认得的字段，其余原样。
func normalizeOrigin(raw json.RawMessage) json.RawMessage {
	if !jsObject(raw) || originKind(raw) != "task-notification" {
		return raw
	}
	var o map[string]json.RawMessage
	if json.Unmarshal(raw, &o) != nil {
		return raw
	}
	out := map[string]any{"kind": "task-notification"}
	for _, k := range []string{"subkind", "fireReason", "producer"} {
		if v, ok := o[k]; ok {
			out[k] = v
		}
	}
	if string(o["sentBySession"]) == "true" {
		out["sentBySession"] = true
	}
	if id, ok := stringField(o, "runId"); ok && runIDPattern.MatchString(id) {
		out["runId"] = id
	}
	if f := o["failure"]; jsObject(f) {
		var v map[string]json.RawMessage
		_ = json.Unmarshal(f, &v)
		msg, ok1 := stringField(v, "message")
		det, ok2 := stringField(v, "details")
		if ok1 && ok2 {
			out["failure"] = map[string]string{"message": msg, "details": det}
		}
	}
	if string(o["taskKind"]) == `"mcp-task"` {
		out["taskKind"] = "mcp-task"
	}
	if t := o["mcpTask"]; jsObject(t) {
		var v map[string]json.RawMessage
		_ = json.Unmarshal(t, &v)
		if d, ok := stringField(v, "description"); ok {
			task := map[string]string{"description": d}
			if r, ok := stringField(v, "reason"); ok {
				task["reason"] = r
			}
			out["mcpTask"] = task
		}
	}
	if t := o["turnLimit"]; jsObject(t) {
		var v map[string]json.RawMessage
		_ = json.Unmarshal(t, &v)
		var turns float64
		note, ok := stringField(v, "note")
		if ok && json.Unmarshal(v["turns"], &turns) == nil && turns == math.Trunc(turns) {
			out["turnLimit"] = map[string]any{"turns": v["turns"], "note": note}
		}
	}
	if n, ok := stringField(o, "noReportNote"); ok {
		out["noReportNote"] = n
	}
	b, _ := json.Marshal(out)
	return b
}

// stringField 对象里的字符串字段。
func stringField(o map[string]json.RawMessage, k string) (string, bool) {
	raw, ok := o[k]
	if !ok || len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	return s, json.Unmarshal(raw, &s) == nil
}

// oneOf v 是不是列表里的某个值。
func oneOf(v jsString, list []string) string {
	if v.ok && slices.Contains(list, v.s) {
		return v.s
	}
	return ""
}

// toMessage 一条记录转成 SessionMessage。
func toMessage(e *entry, parentToolUseID, parentAgentID *string) SessionMessage {
	m := SessionMessage{
		Type: e.Type.str(), UUID: e.uuid(), SessionID: e.SessionID.str(), Message: e.Message,
		ParentToolUseID: parentToolUseID, ParentAgentID: parentAgentID,
		InterruptedByShutdown: e.InterruptedByShutdown.isTrue,
		Timestamp:             e.Timestamp.str(),
	}
	if e.ToolDenialUnanswered.str() == "stream-closed" {
		m.ToolDenialUnanswered = "stream-closed"
	}
	m.ToolResultMeta = toolResultMeta(e)
	if e.is("assistant") && (e.NamesPlanFile.str() == "in_default_directory" || e.NamesPlanFile.str() == "in_project") && e.msg.hasContent && e.msg.isArray && len(e.msg.blocks) == 1 {
		m.NamesPlanFile = e.NamesPlanFile.s
	}
	m.IsCompactSummary = e.IsCompactSummary.isTrue
	m.IsMeta = e.IsMeta.isTrue || e.IsCompactSummary.isTrue || e.IsVisibleInTranscriptOnly.isTrue
	m.IsQueuedCommand = e.queued
	m.ResultEndsInWaitingNote = e.ResultEndsInWaitingNote.isTrue
	m.SpokenLineUUIDs = spokenLines(e.SpokenOnCall)
	if e.completedCommand {
		m.IsCompletedLocalCommand = true
		m.NoCommandRan = e.NoCommandRan.isTrue
	}
	if len(e.Origin) > 0 && string(e.Origin) != "null" {
		if o := normalizeOrigin(e.Origin); truthy(o) {
			m.Origin = o
		}
	}
	return m
}

// spokenLines 语音通话里念过的行。
func spokenLines(raw json.RawMessage) []string {
	if !jsObject(raw) {
		return nil
	}
	var v struct {
		LineUUIDs []json.RawMessage `json:"lineUuids"`
	}
	_ = json.Unmarshal(raw, &v)
	var out []string
	for _, r := range v.LineUUIDs {
		var s string
		if len(r) > 0 && r[0] == '"' && json.Unmarshal(r, &s) == nil && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// toolResultMeta 只有一个工具结果的消息上，关于这个结果的附加说明。
func toolResultMeta(e *entry) []ToolResultMeta {
	var ids []jsString
	if e.msg.hasContent {
		for _, b := range e.msg.blocks {
			if b.object && b.Type.str() == "tool_result" {
				ids = append(ids, b.ToolUseID)
			}
		}
	}
	if len(ids) != 1 {
		return nil
	}
	rewritten := e.ToolResultRewritten.truthy
	meta := ToolResultMeta{
		NonExecutionKind:  oneOf(e.ToolDenialKind, denialKinds),
		CallEnded:         oneOf(e.ToolCallEnded, callEndings),
		RefusedBy:         refusedBy(e),
		InputInvalid:      e.ToolInputInvalid.isTrue && !rewritten,
		RewrittenByPlugin: rewritten,
		InputChanged:      inputChanged(e.ExecutedInput),
	}
	if !rewritten {
		meta.FileRefusal = fileRefusal(e.ToolResultFileRefusal)
		meta.Remedy = remedy(e.ToolResultRemedy)
		meta.ForClaude = forClaude(e.ToolResultForClaude)
	}
	if meta.NonExecutionKind == "" && meta.CallEnded == "" && meta.RefusedBy == "" && meta.Remedy == nil && meta.FileRefusal == nil &&
		!meta.InputInvalid && meta.ForClaude == nil && !meta.RewrittenByPlugin && !meta.InputChanged {
		return nil
	}
	if !ids[0].ok {
		return nil
	}
	meta.ID = ids[0].s
	return []ToolResultMeta{meta}
}

// refusedBy 工具调用被谁拒绝：自动模式、钩子、不询问模式或权限规则。
func refusedBy(e *entry) string {
	var d struct {
		Decision      jsString `json:"decision"`
		Source        jsString `json:"source"`
		ReasonType    jsString `json:"reasonType"`
		ReasonCode    jsString `json:"reasonCode"`
		RuleSource    jsString `json:"ruleSource"`
		NotByDenyRule jsFlag   `json:"notByDenyRule"`
	}
	if jsObject(e.PermissionDecision) {
		_ = json.Unmarshal(e.PermissionDecision, &d)
	}
	if e.ToolDenialFromHost.truthy {
		return ""
	}
	if oneOf(e.ToolDenialKind, automodeDenials) != "" {
		return "auto_mode"
	}
	if d.Decision.str() != "reject" {
		return ""
	}
	if d.ReasonType.str() == "hook" || d.Source.str() == "hook" {
		return "hook"
	}
	if e.ToolDenialAfterRun.truthy {
		return ""
	}
	if d.ReasonType.str() == "mode" && d.ReasonCode.str() == "mode:dontAsk" {
		return "dont_ask"
	}
	if (d.ReasonType.str() == "rule" || d.ReasonType.str() == "subcommandResults" && d.RuleSource.ok) && !d.NotByDenyRule.truthy {
		return "rule"
	}
	return ""
}

// fileRefusal 文件操作被拒的原因。
func fileRefusal(raw json.RawMessage) json.RawMessage {
	var v struct {
		Reason     jsString        `json:"reason"`
		Matches    json.RawMessage `json:"matches"`
		Bytes      json.RawMessage `json:"bytes"`
		Suggestion jsString        `json:"suggestion"`
	}
	if jsObject(raw) {
		_ = json.Unmarshal(raw, &v)
	}
	reason := oneOf(v.Reason, fileRefusals)
	out := map[string]any{"reason": reason}
	switch reason {
	case "":
		return nil
	case "text_repeated":
		n, ok := safeInteger(v.Matches)
		if !ok || n <= 1 {
			return nil
		}
		out["matches"] = n
	case "too_large":
		n, ok := safeInteger(v.Bytes)
		if !ok || n < 0 {
			return nil
		}
		out["bytes"] = n
	case "file_not_found", "folder_not_found", "path_not_found":
		if v.Suggestion.ok {
			out["suggestion"] = v.Suggestion.s
		}
	}
	b, _ := json.Marshal(out)
	return b
}

// safeInteger JSON 数字是不是安全整数。
func safeInteger(raw json.RawMessage) (float64, bool) {
	var f float64
	if len(raw) == 0 || json.Unmarshal(raw, &f) != nil {
		return 0, false
	}
	return f, f == math.Trunc(f) && math.Abs(f) <= 1<<53-1
}

// remedy 补救建议。
func remedy(raw json.RawMessage) json.RawMessage {
	var v struct {
		Kind         jsString `json:"kind"`
		Tool         jsString `json:"tool"`
		CheckFailure jsString `json:"check_failure"`
		LongSleep    jsFlag   `json:"long_sleep"`
		RemovalRisk  jsString `json:"removal_risk"`
	}
	if jsObject(raw) {
		_ = json.Unmarshal(raw, &v)
	}
	var out any
	switch v.Kind.str() {
	case "allow_rule":
		if v.Tool.ok && allowRuleTool.MatchString(v.Tool.s) {
			out = map[string]string{"kind": "allow_rule", "tool": v.Tool.s}
		}
	case "check_failed":
		if c := oneOf(v.CheckFailure, checkFailures); c != "" {
			out = map[string]string{"kind": "check_failed", "check_failure": c}
		}
	case "advice_to_claude":
		if v.LongSleep.isTrue {
			out = map[string]any{"kind": "advice_to_claude", "long_sleep": true}
		} else {
			out = map[string]string{"kind": "advice_to_claude"}
		}
	case "removal_refused":
		if r := oneOf(v.RemovalRisk, removalRisks); r != "" {
			out = map[string]string{"kind": "removal_refused", "removal_risk": r}
		}
	}
	if out == nil {
		return nil
	}
	b, _ := json.Marshal(out)
	return b
}

// forClaude 写给 Claude 的几句说明（1 到 16 句，每句不超过 2000 字）。
func forClaude(raw json.RawMessage) []string {
	if !jsArray(raw) {
		return nil
	}
	var items []json.RawMessage
	_ = json.Unmarshal(raw, &items)
	if len(items) == 0 || len(items) > forClaudeMaxSize {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		var s string
		if len(it) == 0 || it[0] != '"' || json.Unmarshal(it, &s) != nil || s == "" || jsLen(s) > 2000 {
			return nil
		}
		out = append(out, s)
	}
	return out
}

// inputChanged 执行时的输入被改过（插件、设置里的钩子或权限回答）。
func inputChanged(raw json.RawMessage) bool {
	if !jsObject(raw) {
		return false
	}
	var v struct {
		Sources []json.RawMessage `json:"sources"`
	}
	if json.Unmarshal(raw, &v) != nil || len(v.Sources) == 0 {
		return false
	}
	for _, s := range v.Sources {
		var str string
		if len(s) == 0 || s[0] != '"' || json.Unmarshal(s, &str) != nil || !slices.Contains(inputSources, str) {
			return false
		}
	}
	return true
}

// page 按 offset、limit 取一段；limit 不大于 0 时不限条数。
func page[T any](items []T, limit, offset int) []T {
	if limit > 0 {
		return jsSlice(items, offset, offset+limit)
	}
	if offset > 0 {
		return jsSlice(items, offset, len(items))
	}
	return items
}
