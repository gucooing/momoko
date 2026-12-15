package claudesdk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 测试用的会话记录：在临时配置目录里按 Claude Code 的格式写出各种情形（分支、拆开的回复、排队消息、本地命令、压缩、
// 标题与归档、程序启动、目录撞名、子 Agent、大文件压缩分界等），供单元测试与官方 SDK 对照共用。

// row 一行记录。
type row map[string]any

// fixtures 正在写的临时配置目录。
type fixtures struct {
	t      *testing.T
	config string
	// work 放各会话工作目录的地方（真实存在的目录）
	work  string
	clock int
}

func newFixtures(t *testing.T) *fixtures {
	t.Helper()
	f := &fixtures{t: t, config: t.TempDir(), work: t.TempDir()}
	if real, err := filepath.EvalSymlinks(f.work); err == nil {
		f.work = real
	}
	return f
}

// dir 工作目录下的一个子目录（建好）。
func (f *fixtures) dir(parts ...string) string {
	p := filepath.Join(append([]string{f.work}, parts...)...)
	if err := os.MkdirAll(p, 0o755); err != nil {
		f.t.Fatal(err)
	}
	return p
}

// ts 下一个时间戳。
func (f *fixtures) ts() string {
	f.clock++
	return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(f.clock) * time.Second).Format("2006-01-02T15:04:05.000Z")
}

// lines 把记录写成 JSONL（字符串原样写入）；有 uuid 的记录补上会话 id、工作目录、时间等常有的字段。
func (f *fixtures) lines(sid, cwd string, rows []any) []byte {
	var b strings.Builder
	for _, r := range rows {
		switch v := r.(type) {
		case string:
			b.WriteString(v)
		case row:
			if _, ok := v["uuid"]; ok {
				for k, d := range map[string]any{"sessionId": sid, "cwd": cwd, "isSidechain": false, "userType": "external", "version": "2.1.0", "gitBranch": "main"} {
					if _, has := v[k]; !has {
						v[k] = d
					}
				}
				if _, has := v["timestamp"]; !has {
					v["timestamp"] = f.ts()
				}
				if _, has := v["parentUuid"]; !has {
					v["parentUuid"] = nil
				}
			}
			var j bytes.Buffer
			enc := json.NewEncoder(&j)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(v); err != nil {
				f.t.Fatal(err)
			}
			b.Write(bytes.TrimSuffix(j.Bytes(), []byte("\n")))
		}
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

// write 写一个文件（建好上级目录），可指定修改时间。
func (f *fixtures) write(path string, data []byte, mtime time.Time) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		f.t.Fatal(err)
	}
	if !mtime.IsZero() {
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			f.t.Fatal(err)
		}
	}
}

// projectDir 工作目录对应的项目目录。
func (f *fixtures) projectDir(cwd string) string {
	return filepath.Join(f.config, "projects", hashedName(cwd))
}

// session 写一个会话文件，返回路径。
func (f *fixtures) session(cwd, sid string, minute int, rows ...any) string {
	p := filepath.Join(f.projectDir(cwd), sid+".jsonl")
	f.write(p, f.lines(sid, cwd, rows), time.Date(2026, 2, 1, 0, minute, 0, 0, time.UTC))
	return p
}

func user(uuid, parent string, content any, kv ...any) row {
	r := row{"type": "user", "uuid": uuid, "message": map[string]any{"role": "user", "content": content}}
	if parent != "" {
		r["parentUuid"] = parent
	}
	return with(r, kv...)
}

func assistant(uuid, parent, msgID string, content []any, kv ...any) row {
	r := row{"type": "assistant", "uuid": uuid, "message": map[string]any{"id": msgID, "role": "assistant", "type": "message", "model": "claude-test", "content": content, "stop_reason": "end_turn"}}
	if parent != "" {
		r["parentUuid"] = parent
	}
	return with(r, kv...)
}

func attach(uuid, parent string, att map[string]any, kv ...any) row {
	r := row{"type": "attachment", "uuid": uuid, "attachment": att}
	if parent != "" {
		r["parentUuid"] = parent
	}
	return with(r, kv...)
}

func system(uuid, parent, subtype string, kv ...any) row {
	r := row{"type": "system", "uuid": uuid, "subtype": subtype, "level": "info", "content": subtype}
	if parent != "" {
		r["parentUuid"] = parent
	}
	return with(r, kv...)
}

func with(r row, kv ...any) row {
	for i := 0; i+1 < len(kv); i += 2 {
		r[kv[i].(string)] = kv[i+1]
	}
	return r
}

func text(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

func toolUse(id string) map[string]any {
	return map[string]any{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": "ls"}}
}

func toolResult(id string, content any, kv ...any) map[string]any {
	m := map[string]any{"type": "tool_result", "tool_use_id": id, "content": content}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

// 测试会话的 id。
const (
	sidBranches       = "aaaaaaaa-0000-4000-8000-000000000001"
	sidPreserved      = "aaaaaaaa-0000-4000-8000-000000000002"
	sidSegment        = "aaaaaaaa-0000-4000-8000-000000000003"
	sidTitles         = "aaaaaaaa-0000-4000-8000-000000000004"
	sidSidechain      = "aaaaaaaa-0000-4000-8000-000000000005"
	sidSDK            = "aaaaaaaa-0000-4000-8000-000000000006"
	sidContinued      = "aaaaaaaa-0000-4000-8000-000000000007"
	sidNext           = "aaaaaaaa-0000-4000-8000-000000000008"
	sidArchived       = "aaaaaaaa-0000-4000-8000-000000000009"
	sidCollideA       = "aaaaaaaa-0000-4000-8000-00000000000a"
	sidCollideB       = "aaaaaaaa-0000-4000-8000-00000000000b"
	sidLongPath       = "aaaaaaaa-0000-4000-8000-00000000000c"
	sidPrompts        = "aaaaaaaa-0000-4000-8000-00000000000d"
	sidMedia          = "aaaaaaaa-0000-4000-8000-00000000000e"
	sidSubagents      = "aaaaaaaa-0000-4000-8000-00000000000f"
	sidSidecar        = "aaaaaaaa-0000-4000-8000-000000000010"
	sidCross          = "aaaaaaaa-0000-4000-8000-000000000011"
	sidContinuedEmpty = "aaaaaaaa-0000-4000-8000-000000000012"
	sidEmpty          = "aaaaaaaa-0000-4000-8000-000000000013"
	sidBigTail        = "bbbbbbbb-0000-4000-8000-000000000001"
	sidBigStraddle    = "bbbbbbbb-0000-4000-8000-000000000002"
	sidBigKept        = "bbbbbbbb-0000-4000-8000-000000000003"
)

// writeSmall 写小的测试会话（可以提交到测试里直接用的那些情形）。
func (f *fixtures) writeSmall() {
	alpha := f.dir("alpha")
	// 分支、拆开写的回复和工具结果、本地命令、排队消息、元信息、安静回合
	f.session(alpha, sidBranches, 10,
		row{"type": "queue-operation", "operation": "enqueue", "timestamp": f.ts(), "sessionId": sidBranches},
		user("u1", "", "first question"),
		assistant("a1", "u1", "m1", []any{text("let me look")}),
		assistant("a2", "a1", "m1", []any{toolUse("tu1")}),
		assistant("a3", "a2", "m1", []any{toolUse("tu2")}),
		user("r1", "a2", []any{toolResult("tu1", "denied", "is_error", true)}, "sourceToolAssistantUUID", "a2",
			"toolDenialKind", "user-rejected", "permissionDecision", map[string]any{"decision": "reject", "reasonType": "rule"}),
		user("r2", "a3", []any{toolResult("tu2", "ok")}, "sourceToolAssistantUUID", "a3",
			"toolResultFileRefusal", map[string]any{"reason": "text_repeated", "matches": 3},
			"toolResultRemedy", map[string]any{"kind": "allow_rule", "tool": "Bash"},
			"toolResultForClaude", []any{"look again"}, "executedInput", map[string]any{"sources": []any{"mod"}}),
		assistant("a4", "r2", "m2", []any{text("answer")}),
		user("u2", "a4", "abandoned branch"),
		assistant("a5", "u2", "m3", []any{text("old reply")}),
		user("u3", "a4", "new branch"),
		system("s1", "u3", "informational"),
		user("c1", "s1", "<local-command-caveat>Caveat: local command.</local-command-caveat>", "isMeta", true),
		user("c2", "c1", "<command-name>/model</command-name>\n<command-message>model</command-message>\n<command-args></command-args>"),
		user("c3", "c2", "<local-command-stdout>Set model</local-command-stdout>"),
		assistant("a6", "c3", "m4", []any{toolUse("tu3")}),
		user("i1", "a6", []any{toolResult("tu3", "[Request interrupted by user for tool use]", "is_error", true)}),
		user("i2", "i1", []any{text("[Request interrupted by user]")}),
		attach("q1", "i2", map[string]any{"type": "queued_command", "prompt": "while you work", "source_uuid": "src-1", "delivery_id": "d1", "commandMode": "prompt", "origin": map[string]any{"kind": "human"}}),
		row{"type": "queue-operation", "operation": "remove", "reason": "absorbed_mid_turn", "deliveryId": "d1", "commandUuid": "src-1", "timestamp": f.ts(), "sessionId": sidBranches},
		attach("q1b", "q1", map[string]any{"type": "queued_command", "prompt": "not delivered", "source_uuid": "src-1b", "delivery_id": "d2", "commandMode": "prompt"}),
		assistant("a7", "q1b", "m5", []any{text("got it")}),
		attach("q2", "a7", map[string]any{"type": "queued_command", "prompt": []any{text("task done")}, "source_uuid": "src-2", "commandMode": "task-notification",
			"runId": "run-7", "origin": map[string]any{"kind": "task-notification", "producer": "session-task", "extra": 1, "failure": map[string]any{"message": "m", "details": "d"}}}),
		assistant("a8", "q2", "m6", []any{text("noted")}, "namesPlanFile", "in_project"),
		attach("q5", "a8", map[string]any{"type": "queued_command", "prompt": "stop that", "source_uuid": "src-5", "commandMode": "prompt"}),
		user("i3", "q5", "[Request interrupted by user]"),
		attach("q6", "i3", map[string]any{"type": "queued_command", "prompt": "copy one", "source_uuid": "src-6", "delivery_id": "d6", "commandMode": "prompt"}),
		assistant("a10", "q6", "m8", []any{text("first reply")}),
		attach("q7", "a10", map[string]any{"type": "queued_command", "prompt": "copy two", "source_uuid": "src-6", "delivery_id": "d6", "commandMode": "prompt"}),
		row{"type": "queue-operation", "operation": "remove", "reason": "absorbed_mid_turn", "deliveryId": "d6", "timestamp": f.ts(), "sessionId": sidBranches},
		assistant("a11", "q7", "m9", []any{text("second reply")}),
		user("v1", "a11", "shown only in transcript", "isVisibleInTranscriptOnly", true),
		user("o1", "v1", "from a channel", "isMeta", true, "origin", map[string]any{"kind": "channel", "server": "x"}),
		user("o2", "o1", "hidden meta", "isMeta", true),
		assistant("a9", "o2", "m7", []any{text("No response requested.")}, "closesQuietTurn", true),
		attach("q3", "a9", map[string]any{"type": "queued_command", "prompt": "plugin says hi", "source_uuid": "src-3", "origin": map[string]any{"kind": "plugin", "name": "my-plugin"}}),
		attach("q4", "q3", map[string]any{"type": "queued_command", "prompt": "forwarded", "forwardedIntent": map[string]any{"lineage": "x"}}),
		attach("h1", "a9", map[string]any{"type": "hook_additional_context", "content": []any{"x"}}),
		row{"type": "progress", "uuid": "p1", "parentUuid": "a9", "data": map[string]any{}},
		user("sc1", "a9", "sidechain row", "isSidechain", true),
		`{"type":"user","uuid":"broken"`,
		row{"type": "last-prompt", "lastPrompt": "new branch", "sessionId": sidBranches},
	)

	// 压缩时保留了一组消息：保留的消息接在摘要后面，压缩后的消息接在保留的最后一条后面
	f.session(alpha, sidPreserved, 11,
		user("u1", "", "before compaction"),
		assistant("a1", "u1", "m1", []any{text("old answer")}),
		user("u2", "a1", "kept question"),
		assistant("a2", "u2", "m2", []any{text("kept answer")}),
		system("b1", "", "compact_boundary", "logicalParentUuid", "a2", "compactMetadata", map[string]any{"trigger": "auto", "preservedMessages": map[string]any{"uuids": []any{"u2", "a2"}, "anchorUuid": "s1"}}),
		user("s1", "b1", "Summary of earlier conversation", "isCompactSummary", true),
		user("u3", "s1", "after compaction"),
		assistant("a3", "u3", "m3", []any{text("new answer")}),
	)
	// 压缩时保留了一段连续的消息
	f.session(alpha, sidSegment, 12,
		user("u1", "", "before compaction"),
		assistant("a1", "u1", "m1", []any{text("old answer")}),
		user("u2", "a1", "segment head"),
		assistant("a2", "u2", "m2", []any{text("segment tail")}),
		system("b1", "", "compact_boundary", "logicalParentUuid", "a2", "compactMetadata", map[string]any{"preservedSegment": map[string]any{"headUuid": "u2", "anchorUuid": "s1", "tailUuid": "a2"}}),
		user("s1", "b1", "Summary", "isCompactSummary", true),
		user("u3", "s1", "after compaction"),
		assistant("a3", "u3", "m3", []any{text("new answer")}),
		row{"type": "custom-title", "customTitle": "", "sessionId": sidSegment},
	)

	// 标题：结尾的自定义标题、旁边文件里的标题、AI 标题、标签、搬过家的工作目录、分支
	beta := f.dir("beta")
	f.session(beta, sidTitles, 13,
		row{"type": "ai-title", "aiTitle": "AI title in head", "sessionId": sidTitles},
		user("u1", "", "<command-name>/init</command-name>", "gitBranch", "feature/x"),
		user("u2", "u1", "<bash-input>ls -la</bash-input>"),
		assistant("a1", "u2", "m1", []any{text("listing")}),
		row{"type": "custom-title", "customTitle": "Older title", "sessionId": sidTitles},
		`{"type":"custom-title","customTitle":"Broken {"type":"custom-title","customTitle":"Recovered title","sessionId":"x"}`,
		row{"type": "tag", "tag": "important", "sessionId": sidTitles},
		row{"type": "relocated", "relocatedCwd": filepath.Join(beta, "moved"), "sessionId": sidTitles},
		row{"type": "summary", "summary": "a summary", "leafUuid": "a1"},
		assistant("a2", "a1", "m2", []any{text("end")}, "gitBranch", "release"),
	)
	f.write(filepath.Join(f.projectDir(beta), sidTitles, "custom-title.json"), []byte(`{"customTitle":"sidecar\u0007title"}`), time.Time{})

	// 子 Agent 的会话文件放错了地方：第一行就是子 Agent 的，不当会话列出
	f.session(beta, sidSidechain, 14, user("u1", "", "sidechain first", "isSidechain", true))

	// SDK 启动的会话（不带程序启动的会话时不列）
	f.session(beta, sidSDK, 15, user("u1", "", "from sdk", "entrypoint", "sdk-ts"), assistant("a1", "u1", "m1", []any{text("hi")}))

	// 接续到了别的会话：新会话里有消息时旧的不列
	f.session(beta, sidContinued, 16, user("u1", "", "old session"), assistant("a1", "u1", "m1", []any{text("hi")}),
		row{"type": "continued-in", "continuedInSessionId": sidNext})
	f.session(beta, sidNext, 17, user("u1", "", "continued session"))
	f.session(beta, sidContinuedEmpty, 27, user("u1", "", "continued into an empty session"), row{"type": "continued-in", "continuedInSessionId": sidEmpty})
	f.session(beta, sidEmpty, 28, row{"type": "custom-title", "customTitle": "only a title", "sessionId": sidEmpty})

	// 归档后又发了一句提问
	f.session(beta, sidArchived, 18, user("u1", "", "archived question", "timestamp", "2026-01-01T00:00:00.000Z"),
		user("u2", "u1", "asked after archiving", "timestamp", "2026-03-01T00:00:00.000Z", "origin", map[string]any{"kind": "human"}))
	f.write(filepath.Join(f.projectDir(beta), sidArchived, "archived.json"), []byte(`{"archived":true,"at":"2026-02-01T00:00:00.000Z"}`), time.Time{})

	// 目录撞名：x-y 与 x/y 的项目目录名相同，各自只列自己的
	xy := f.dir("x-y")
	xSlashY := f.dir("x", "y")
	f.session(xy, sidCollideA, 19, user("u1", "", "in x-y", "cwd", xy))
	f.session(xy, sidCollideB, 20, user("u1", "", "in x/y", "cwd", xSlashY))

	// 很长的工作目录：项目目录名截断后加哈希
	long := f.dir(strings.Repeat("deep", 30), strings.Repeat("path", 30))
	f.session(long, sidLongPath, 21, user("u1", "", "long path"))

	// 第一句提问的各种写法：粘贴块、元信息、命令、跨会话消息
	gamma := f.dir("gamma")
	f.session(gamma, sidPrompts, 22,
		user("u0", "", "meta first", "isMeta", true),
		user("u1", "u0", []any{text("<ide_opened_file>x</ide_opened_file>"), text("Explain this:\n\n<pasted_content id=\"0a1b\">\nline one\nline two\n</pasted_content id=\"0a1b\">\n\nthanks " + strings.Repeat("长", 210))}),
	)
	f.session(gamma, sidMedia, 23,
		user("u1", "", []any{map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": "AAAA"}}}),
		user("u2", "u1", "<cross-session-message from=\"other\">\\n\\nhello from another session</cross-session-message>"),
	)

	f.session(gamma, sidSidecar, 25, user("u1", "", "<cross-session-message from=\"peer\">\n\nping from a peer</cross-session-message>"))
	f.write(filepath.Join(f.projectDir(gamma), sidSidecar, "custom-title.json"), []byte(`{"customTitle":"  侧\u200d边\u0007标题 \u200dx  "}`), time.Time{})
	f.session(gamma, sidCross, 26, user("u1", "", "<cross-session-message from=\"peer\">\n\nping from a peer</cross-session-message>"))

	// 子 Agent：嵌套目录、meta.json、被取消的重复工具结果
	sub := f.session(gamma, sidSubagents, 24, user("u1", "", "spawn agents"), assistant("a1", "u1", "m1", []any{toolUse("task1")}))
	subDir := filepath.Join(strings.TrimSuffix(sub, ".jsonl"), "subagents")
	f.write(filepath.Join(subDir, "agent-a0000000000000001.jsonl"), f.lines(sidSubagents, gamma, []any{
		user("s1", "", "do the task", "isSidechain", true, "agentId", "a0000000000000001"),
		assistant("s2", "s1", "sm1", []any{toolUse("t1")}, "isSidechain", true, "agentId", "a0000000000000001"),
		user("s3", "s2", []any{toolResult("t1", "cancelled")}, "isSidechain", true, "toolDenialKind", "cancelled", "agentId", "a0000000000000001"),
		user("s4", "s2", []any{toolResult("t1", "real result")}, "isSidechain", true, "agentId", "a0000000000000001"),
		user("s5", "s4", "meta note", "isSidechain", true, "isMeta", true, "agentId", "a0000000000000001"),
		assistant("s6", "s5", "sm2", []any{text("done")}, "isSidechain", true, "agentId", "a0000000000000001"),
	}), time.Time{})
	f.write(filepath.Join(subDir, "agent-a0000000000000001.meta.json"), []byte(`{"toolUseId":"task1","agentType":"general-purpose"}`), time.Time{})
	f.write(filepath.Join(subDir, "nested", "agent-a0000000000000002.jsonl"), f.lines(sidSubagents, gamma, []any{
		user("n1", "", "nested task", "isSidechain", true),
		attach("n2", "n1", map[string]any{"type": "queued_command", "prompt": "meta queued", "isMeta": true}, "isSidechain", true),
		assistant("n3", "n2", "nm1", []any{text("ok")}, "isSidechain", true),
	}), time.Time{})
	f.write(filepath.Join(subDir, "nested", "agent-a0000000000000002.meta.json"), []byte(`{"toolUseId":"bad id!","parentAgentId":"a0000000000000001"}`), time.Time{})
}

// filler 一条占地方的旧消息（让文件超过跳过压缩前内容的大小）。
func filler(i int, parent string, size int) []any {
	u := fmt.Sprintf("old-u%d", i)
	a := fmt.Sprintf("old-a%d", i)
	return []any{
		user(u, parent, strings.Repeat("x", size)),
		assistant(a, u, fmt.Sprintf("old-m%d", i), []any{text("ok")}),
	}
}

// writeBig 写超过 5 MiB 的会话：跳过压缩前内容的几种情形。
func (f *fixtures) writeBig() {
	delta := f.dir("delta")
	// 结尾 2 MiB 里有不保留原文的压缩分界：只读结尾那一段
	var rows []any
	parent := ""
	for i := 0; i < 60; i++ {
		rows = append(rows, filler(i, parent, 100_000)...)
		parent = fmt.Sprintf("old-a%d", i)
	}
	rows = append(rows,
		system("b1", "", "compact_boundary", "logicalParentUuid", parent, "compactMetadata", map[string]any{"trigger": "auto"}),
		user("s1", "b1", "Summary", "isCompactSummary", true),
		user("u1", "s1", "after"),
		assistant("a1", "u1", "old-m3", []any{text("same id as an old reply")}),
	)
	f.session(delta, sidBigTail, 30, rows...)

	// 压缩分界那一行跨过 1 MiB 的分块边界、又以 {"parentUuid" 开头：顺序读时不认它，之前的内容保留
	rows = nil
	parent = ""
	for i := 0; i < 80; i++ {
		rows = append(rows, filler(i, parent, 10_000)...)
		parent = fmt.Sprintf("old-a%d", i)
	}
	head := len(f.lines(sidBigStraddle, delta, rows))
	pad := user("pad", parent, "")
	overhead := len(f.lines(sidBigStraddle, delta, []any{pad}))
	pad["message"] = map[string]any{"role": "user", "content": strings.Repeat("p", 1024*1024-100-head-overhead)}
	rows = append(rows, pad)
	boundary := `{"parentUuid":null,"logicalParentUuid":"pad","isSidechain":false,"type":"system","subtype":"compact_boundary","uuid":"b1","sessionId":"` + sidBigStraddle + `","timestamp":"2026-01-02T00:00:00.000Z","content":"` + strings.Repeat("c", 500) + `"}`
	rows = append(rows, boundary, user("s1", "b1", "Summary", "isCompactSummary", true))
	parent = "s1"
	for j := 0; j < 50; j++ {
		rows = append(rows, user(fmt.Sprintf("n-u%d", j), parent, strings.Repeat("y", 100_000)),
			assistant(fmt.Sprintf("n-a%d", j), fmt.Sprintf("n-u%d", j), fmt.Sprintf("n-m%d", j), []any{text("ok")}))
		parent = fmt.Sprintf("n-a%d", j)
	}
	rows = append(rows, assistant("last", parent, "old-m2", []any{text("same id as an old reply")}))
	f.session(delta, sidBigStraddle, 31, rows...)

	// 保留了一组消息的压缩分界在结尾：结尾那段自成一体时只读结尾
	rows = nil
	parent = ""
	for i := 0; i < 60; i++ {
		rows = append(rows, filler(i, parent, 100_000)...)
		parent = fmt.Sprintf("old-a%d", i)
	}
	rows = append(rows,
		assistant("first", parent, "fresh-0", []any{text("first in tail")}),
		user("k1", "first", "kept question"),
		assistant("k2", "k1", "kept-m", []any{text("kept answer")}),
		system("b1", "", "compact_boundary", "compactMetadata", map[string]any{"preservedMessages": map[string]any{"uuids": []any{"k1", "k2"}, "anchorUuid": "s1"}}),
		user("s1", "b1", "Summary", "isCompactSummary", true),
		user("u1", "s1", "after"),
		assistant("a1", "u1", "old-m5", []any{text("same id as an old reply")}),
	)
	f.session(delta, sidBigKept, 32, rows...)
}
