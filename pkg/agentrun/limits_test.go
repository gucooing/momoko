package agentrun

import (
	"encoding/json"
	"testing"

	v1 "momoko/api/gen/v1"
)

// limitsSink 只记下报上来的额度。
type limitsSink struct {
	discard
	got []*v1.AgentLimits
}

func (s *limitsSink) Limits(l *v1.AgentLimits) { s.got = append(s.got, l) }

func TestClaudeRateLimit(t *testing.T) {
	sink := &limitsSink{}
	c := &claudeConn{h: sink, plan: "max", windows: map[string]*v1.AgentLimitWindow{}}

	// 顶层只有现在限着的那个窗口
	c.rateLimit(json.RawMessage(`{"status":"allowed","rateLimitType":"five_hour","utilization":0.02,"resetsAt":1765800000}`))
	// 新版本带各个窗口的读数（字段名不公开，按窗口键认），其中有 Fable 的每周限额；认不出的窗口不要
	c.rateLimit(json.RawMessage(`{"status":"allowed_warning","rateLimitType":"seven_day","utilization":0.78,
		"perWindow":{"five_hour":{"utilization":0.03,"resetsAt":1765800000},"seven_day":{"utilization":0.78,"resetsAt":1766100000},
		"seven_day_overage_included":{"utilization":0.1},"someday":{"utilization":0.5}}}`))
	// 没有读数的不报
	c.rateLimit(json.RawMessage(`{"status":"allowed"}`))

	if len(sink.got) != 2 {
		t.Fatalf("报了 %d 次，应为 2", len(sink.got))
	}
	last := sink.got[1]
	if last.Plan != "max" || len(last.Windows) != 3 {
		t.Fatalf("最后一次 = %v", last)
	}
	five, week, fable := last.Windows[0], last.Windows[1], last.Windows[2]
	if five.Minutes != 300 || int(five.UsedPercent+0.5) != 3 || five.ResetsAt.GetSeconds() != 1765800000 {
		t.Errorf("5 小时 = %v", five)
	}
	if week.Minutes != 10080 || int(week.UsedPercent+0.5) != 78 || week.Scope != "" {
		t.Errorf("每周 = %v", week)
	}
	if fable.Minutes != 10080 || int(fable.UsedPercent+0.5) != 10 || fable.Scope != "Fable" {
		t.Errorf("Fable 每周 = %v", fable)
	}
}

func TestClaudeUsage(t *testing.T) {
	out, err := claudeUsage([]byte(`{
		"five_hour":{"utilization":3,"resets_at":"2026-12-15T15:00:00.123456+00:00"},
		"seven_day":{"utilization":91,"resets_at":null},"seven_day_opus":null,
		"seven_day_sonnet":{"utilization":12,"resets_at":"2026-12-16T14:00:00Z"},
		"limits":[
			{"kind":"session","group":"session","percent":3,"resets_at":"2026-12-15T15:00:00Z","scope":null},
			{"kind":"weekly_all","group":"weekly","percent":91,"resets_at":null},
			{"kind":"weekly_scoped","group":"weekly","percent":12,"resets_at":null,"scope":{"model":{"display_name":"Sonnet"}}},
			{"kind":"weekly_scoped","group":"weekly","percent":47,"resets_at":"2026-12-16T14:00:00Z","scope":{"model":{"display_name":"Fable"},"surface":null}},
			{"kind":"weekly_scoped","group":"weekly","percent":5,"resets_at":null,"scope":{"model":null,"surface":{"display_name":"Design"}}},
			"看不懂的一行"
		],
		"extra_usage":{"is_enabled":true,"utilization":20}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		minutes int32
		scope   string
		percent float64
		resets  bool
	}{{300, "", 3, true}, {10080, "", 91, false}, {10080, "Sonnet", 12, true}, {10080, "Fable", 47, true}}
	if len(out.Windows) != len(want) {
		t.Fatalf("windows = %v", out.Windows)
	}
	for i, w := range want {
		if got := out.Windows[i]; got.Minutes != w.minutes || got.Scope != w.scope || got.UsedPercent != w.percent || (got.ResetsAt != nil) != w.resets {
			t.Errorf("第 %d 个 = %v，应为 %v", i, got, w)
		}
	}
	if len(out.Amounts) != 1 || out.Amounts[0].GetUsedPercent() != 20 {
		t.Errorf("amounts = %v", out.Amounts)
	}
}

func TestCodexLimitSnapshot(t *testing.T) {
	var buckets map[string]codexLimitSnapshot
	raw := `{
		"codex":{"limitId":"codex","planType":"team","primary":{"usedPercent":1,"windowDurationMins":300,"resetsAt":1765800000},
			"secondary":{"usedPercent":38,"windowDurationMins":10080},"credits":{"hasCredits":true,"unlimited":false,"balance":"12.5"},
			"individualLimit":{"limit":"100","used":"25","unit":"usd","remainingPercent":75,"resetsAt":1767000000}},
		"other":{"limitId":"other","limitName":"GPT-6 Astra","primary":{"usedPercent":5,"windowDurationMins":43200},
			"credits":{"hasCredits":false,"unlimited":false}}
	}`
	if err := json.Unmarshal([]byte(raw), &buckets); err != nil {
		t.Fatal(err)
	}
	out := &v1.AgentLimits{}
	buckets["codex"].addTo(out)
	buckets["other"].addTo(out)

	if out.Plan != "team" || len(out.Windows) != 3 || len(out.Amounts) != 2 {
		t.Fatalf("out = %v", out)
	}
	if out.Windows[0].Scope != "" || out.Windows[2].Scope != "GPT-6 Astra" || out.Windows[2].Minutes != 43200 {
		t.Errorf("windows = %v", out.Windows)
	}
	credits, spend := out.Amounts[0], out.Amounts[1]
	if credits.Kind != v1.AgentLimitAmountKind_AGENT_LIMIT_AMOUNT_KIND_BALANCE || credits.Balance != "12.5" || credits.Unit != "credit" {
		t.Errorf("余额 = %v", credits)
	}
	if spend.Kind != v1.AgentLimitAmountKind_AGENT_LIMIT_AMOUNT_KIND_SPEND || spend.Used != "25" || spend.Limit != "100" ||
		spend.Unit != "usd" || spend.GetUsedPercent() != 25 {
		t.Errorf("花费上限 = %v", spend)
	}

	resets := (&codexResetCredits{Available: 2, Credits: []struct {
		ID          string  `json:"id"`
		ResetType   string  `json:"resetType"`
		Title       *string `json:"title"`
		Description *string `json:"description"`
		GrantedAt   int64   `json:"grantedAt"`
		ExpiresAt   *int64  `json:"expiresAt"`
	}{{ID: "r1", ResetType: "codexRateLimits", GrantedAt: 1765000000}}}).proto()
	if resets.Available != 2 || len(resets.Cards) != 1 || resets.Cards[0].ExpiresAt != nil {
		t.Errorf("重置卡 = %v", resets)
	}
}
