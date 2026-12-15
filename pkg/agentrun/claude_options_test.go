package agentrun

import (
	"strings"
	"testing"

	v1 "momoko/api/gen/v1"
)

// claudeSettingsArg 启动参数里 --settings 的值（没有为空）。
func claudeSettingsArg(t *testing.T, o *v1.AgentOptions) string {
	t.Helper()
	cfg, err := (&claudeConn{}).config(Launch{Options: o})
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range cfg.Args {
		if a == "--settings" {
			return cfg.Args[i+1]
		}
	}
	return ""
}

func TestClaudeUltracodeOption(t *testing.T) {
	if got := claudeSettingsArg(t, &v1.AgentOptions{Effort: "max", Ultracode: true}); !strings.Contains(got, `"ultracode":true`) {
		t.Errorf("开了 Ultracode 时 --settings = %q", got)
	}
	if got := claudeSettingsArg(t, &v1.AgentOptions{Effort: "max"}); got != "" {
		t.Errorf("没开时不该带 --settings：%q", got)
	}
}
