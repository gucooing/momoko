package agentrun

import (
	"encoding/json"
	"testing"

	v1 "momoko/api/gen/v1"
)

// Claude Code 的工具调用分几步来（调用、结果）：每一步发的都是这次调用完整的样子，命令不会被结果那一步盖掉；
// 转到后台的命令带上 Claude Code 给的输出文件。
func TestClaudeToolKeepsCall(t *testing.T) {
	v := newClaudeConv()
	use := v.assistant("a1", "", "m1", []json.RawMessage{json.RawMessage(`{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"npm run dev","description":"开发服务器","run_in_background":true}}`)})
	if len(use) != 1 || use[0].GetTool().GetCommand() != "npm run dev" {
		t.Fatalf("use = %v", use)
	}
	res := v.toolResults(
		[]json.RawMessage{json.RawMessage(`{"type":"tool_result","tool_use_id":"t1","content":"Command running in background with ID: b1."}`)},
		json.RawMessage(`{"stdout":"","backgroundTaskId":"b1","backgroundOutputPath":"C:\\tmp\\tasks\\b1.output"}`),
	)
	if len(res) != 1 {
		t.Fatalf("res = %v", res)
	}
	got := res[0].GetTool()
	if got.Command != "npm run dev" || got.Description != "开发服务器" || got.Kind != use[0].GetTool().Kind ||
		got.OutputFile != `C:\tmp\tasks\b1.output` || got.Status != v1.AgentToolStatus_AGENT_TOOL_STATUS_COMPLETED {
		t.Fatalf("result = %v", got)
	}
	// 发出去的是副本：之后再改不影响已经发出去的
	v.tool("t1", func(c *v1.AgentToolCall) { c.Status = v1.AgentToolStatus_AGENT_TOOL_STATUS_BACKGROUND })
	if got.Status != v1.AgentToolStatus_AGENT_TOOL_STATUS_COMPLETED {
		t.Fatal("sent event changed")
	}
}
