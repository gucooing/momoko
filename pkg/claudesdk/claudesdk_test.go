package claudesdk

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// 不需要 node 的测试：目录名、分页、压缩分界的判断，以及在测试会话上的读写结果（结果已与官方 SDK 对照过，见 official_test.go）。

func TestProjectName(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	cases := map[string]string{
		`D:\Github\momoko`:     "D--Github-momoko",
		"/home/me/proj.v2":     "-home-me-proj-v2",
		"a😀b":                  "a--b",
		`E:\ps\蓝色星原`:           "E--ps-----",
		"C:/Users/x/AppData_1": "C--Users-x-AppData-1",
	}
	for in, want := range cases {
		if got := projectName(in); got != want {
			t.Errorf("projectName(%q) = %q, want %q", in, got, want)
		}
	}
	long := "/" + strings.Repeat("abc/", 60)
	got := projectName(long)
	if want := sanitizeName(long)[:200] + "-" + nameHash(long); got != want || len(got) <= 200 {
		t.Errorf("长目录名 %q", got)
	}
	// 32 位字符串哈希：与 Java 的 String.hashCode 相同，取绝对值后 36 进制
	if got, want := nameHash("hello"), strconv.FormatInt(99162322, 36); got != want {
		t.Errorf("nameHash(hello) = %s, want %s", got, want)
	}
	if got, want := nameHash("polygenelubricants"), strconv.FormatInt(2147483648, 36); got != want {
		t.Errorf("nameHash 最小整数 = %s, want %s", got, want)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CLAUDE_CODE_PROJECT_DIR_NAME", "fixed_name")
	if got := projectName(`D:\any`); got != "fixed_name" {
		t.Errorf("指定目录名无效: %q", got)
	}
	t.Setenv("CLAUDE_CODE_PROJECT_DIR_NAME", "nul")
	if got := projectName(`D:\any`); got != "D--any" {
		t.Errorf("设备名不该当目录名: %q", got)
	}
}

func TestPage(t *testing.T) {
	items := []int{0, 1, 2, 3, 4, 5}
	cases := []struct {
		limit, offset int
		want          []int
	}{
		{0, 0, items},
		{2, 0, []int{0, 1}},
		{2, 3, []int{3, 4}},
		{0, 4, []int{4, 5}},
		{10, 5, []int{5}},
		{2, 9, []int{}},
		{2, -3, []int{3, 4}},
		{0, -3, items},
		{-1, 2, []int{2, 3, 4, 5}},
	}
	for _, c := range cases {
		if got := page(items, c.limit, c.offset); !slices.Equal(got, c.want) {
			t.Errorf("page(limit=%d, offset=%d) = %v, want %v", c.limit, c.offset, got, c.want)
		}
	}
}

func TestLastResetLine(t *testing.T) {
	plain := `{"type":"system","subtype":"compact_boundary","uuid":"b"}`
	kept := `{"type":"system","subtype":"compact_boundary","uuid":"b","compactMetadata":{"preservedSegment":{"headUuid":"h"}}}`
	far := `{"parentUuid":null,"cwd":"` + strings.Repeat("x", 300) + `","type":"system","subtype":"compact_boundary","uuid":"b"}`
	buf := func(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }
	if got := lastResetLine(buf(`{"a":1}`, plain, `{"b":2}`), false); got != 8 {
		t.Errorf("不保留原文的分界: %d", got)
	}
	if got := lastResetLine(buf(`{"a":1}`, kept, `{"b":2}`), false); got != 0 {
		t.Errorf("保留原文的分界不该截: %d", got)
	}
	if got := lastResetLine(buf(`{"a":1}`, far), false); got != 0 {
		t.Errorf("标记不在行首 256 字节内不该截: %d", got)
	}
	// 跨 1 MiB 分块的行：前一块里的部分以 {"type":"system" 开头才认
	straddle := func(line string) []byte {
		head := []byte(`{"pad":"` + strings.Repeat("p", readChunk-100-11) + `"}` + "\n")
		return append(head, []byte(line+"\n")...)
	}
	sys := `{"type":"system","subtype":"compact_boundary","uuid":"b","content":"` + strings.Repeat("c", 300) + `"}`
	par := `{"parentUuid":null,"type":"system","subtype":"compact_boundary","uuid":"b","content":"` + strings.Repeat("c", 300) + `"}`
	if b := straddle(sys); lastResetLine(b, true) != bytes.IndexByte(b, '\n')+1 {
		t.Errorf("跨块且以 system 开头的分界没认")
	}
	if b := straddle(par); lastResetLine(b, true) != 0 || lastResetLine(b, false) == 0 {
		t.Errorf("跨块且以 parentUuid 开头的分界：顺序读时不认，整段读时认")
	}
}

// loadFixtures 写好小的测试会话并指向它们。
func loadFixtures(t *testing.T) *fixtures {
	t.Helper()
	f := newFixtures(t)
	f.writeSmall()
	t.Setenv("CLAUDE_CONFIG_DIR", f.config)
	t.Setenv("CLAUDE_CODE_PROJECT_DIR_NAME", "")
	return f
}

func uuids(ms []SessionMessage) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.UUID
	}
	return out
}

func TestGetSessionMessages(t *testing.T) {
	loadFixtures(t)
	ms, err := GetSessionMessages(sidBranches, GetSessionMessagesOptions{IncludeSystemMessages: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"u1", "a1", "a2", "a3", "r1", "r2", "a4", "u3", "s1", "c2", "c3", "a6", "i1", "i2", "src-1", "src-1b", "a7", "src-2", "a8", "src-5", "i3", "a10", "src-6", "a11", "v1", "o1", "src-3"}
	if got := uuids(ms); !slices.Equal(got, want) {
		t.Fatalf("消息顺序\n got %v\nwant %v", got, want)
	}
	by := map[string]SessionMessage{}
	for _, m := range ms {
		by[m.UUID] = m
	}
	if m := by["r1"].ToolResultMeta; len(m) != 1 || m[0].ID != "tu1" || m[0].NonExecutionKind != "user-rejected" || m[0].RefusedBy != "rule" {
		t.Errorf("r1 的工具结果说明: %+v", m)
	}
	if !by["c2"].IsCompletedLocalCommand || !by["src-1"].IsQueuedCommand || !by["v1"].IsMeta || by["a8"].NamesPlanFile != "in_project" {
		t.Errorf("标记不对: %+v %+v %+v", by["c2"], by["src-1"], by["v1"])
	}
	if o := string(by["src-2"].Origin); !strings.Contains(o, `"runId":"run-7"`) || strings.Contains(o, "extra") {
		t.Errorf("任务通知的来源: %s", o)
	}
	if c := string(by["src-3"].Message); !strings.Contains(c, "The my-plugin plugin sent a message while you were working") {
		t.Errorf("插件消息: %s", c)
	}
	page, _ := GetSessionMessages(sidBranches, GetSessionMessagesOptions{Limit: 2, Offset: 3})
	if got := uuids(page); !slices.Equal(got, []string{"a3", "r1"}) {
		t.Errorf("分页: %v", got)
	}
	for _, id := range []string{sidPreserved, sidSegment} {
		ms, _ := GetSessionMessages(id, GetSessionMessagesOptions{IncludeSystemMessages: true})
		if got := uuids(ms); !slices.Equal(got, []string{"b1", "s1", "u2", "a2", "u3", "a3"}) {
			t.Errorf("%s 压缩后接回保留的消息: %v", id, got)
		}
	}
	if ms, _ := GetSessionMessages("not-a-uuid", GetSessionMessagesOptions{}); ms == nil || len(ms) != 0 {
		t.Errorf("无效 id 应返回空数组")
	}
}

func TestSubagents(t *testing.T) {
	loadFixtures(t)
	ids, _ := ListSubagents(sidSubagents, SessionOptions{})
	if !slices.Equal(ids, []string{"a0000000000000001", "a0000000000000002"}) {
		t.Fatalf("子 Agent: %v", ids)
	}
	ms, _ := GetSubagentMessages(sidSubagents, "a0000000000000001", GetSessionMessagesOptions{})
	if got := uuids(ms); !slices.Equal(got, []string{"s1", "s2", "s4", "s5", "s6"}) {
		t.Errorf("被取消的重复工具结果不该出现: %v", got)
	}
	if ms[0].ParentToolUseID == nil || *ms[0].ParentToolUseID != "task1" || ms[0].ParentAgentID != nil || !ms[3].IsMeta {
		t.Errorf("父调用、元信息: %+v", ms[0])
	}
	ms, _ = GetSubagentMessages(sidSubagents, "a0000000000000002", GetSessionMessagesOptions{})
	if len(ms) != 3 || !ms[1].IsQueuedCommand || !ms[1].IsMeta || ms[0].ParentToolUseID != nil || ms[0].ParentAgentID == nil || *ms[0].ParentAgentID != "a0000000000000001" {
		t.Errorf("嵌套的子 Agent: %+v", ms)
	}
}

func TestSessionInfoAndList(t *testing.T) {
	f := loadFixtures(t)
	info, _ := GetSessionInfo(sidTitles, SessionOptions{})
	if info == nil || info.CustomTitle != "Recovered title" || info.Summary != "Recovered title" || info.Tag != "important" ||
		info.GitBranch != "release" || info.FirstPrompt != "! ls -la" || info.Cwd != filepath.Join(f.work, "beta", "moved") {
		t.Errorf("标题等: %+v", info)
	}
	if info, _ := GetSessionInfo(sidSidecar, SessionOptions{}); info == nil || info.CustomTitle != "侧\u200d边 标题  x" {
		t.Errorf("旁边文件里的标题: %+v", info)
	}
	if info, _ := GetSessionInfo(sidArchived, SessionOptions{}); info == nil || info.Archived == nil || *info.Archived {
		t.Errorf("归档后又提问算取消归档: %+v", info)
	}
	if info, _ := GetSessionInfo(sidSidechain, SessionOptions{}); info != nil {
		t.Errorf("子 Agent 的会话不该有概要")
	}
	ids := func(list []SessionInfo) []string {
		out := make([]string, len(list))
		for i, s := range list {
			out[i] = s.SessionID
		}
		return out
	}
	all, _ := ListSessions(ListSessionsOptions{})
	got := ids(all)
	if slices.Contains(got, sidSidechain) || slices.Contains(got, sidContinued) || !slices.Contains(got, sidContinuedEmpty) || !slices.Contains(got, sidSDK) {
		t.Errorf("全部会话: %v", got)
	}
	no := false
	quiet, _ := ListSessions(ListSessionsOptions{IncludeProgrammatic: &no})
	if slices.Contains(ids(quiet), sidSDK) {
		t.Errorf("不带程序启动的会话时不该有 SDK 会话")
	}
	for dir, want := range map[string]string{filepath.Join(f.work, "x-y"): sidCollideA, filepath.Join(f.work, "x", "y"): sidCollideB} {
		list, _ := ListSessions(ListSessionsOptions{Dir: dir})
		if got := ids(list); !slices.Equal(got, []string{want}) {
			t.Errorf("撞名目录 %s 只列自己的会话: %v", dir, got)
		}
	}
	paged, _ := ListSessions(ListSessionsOptions{Limit: 2, Offset: 1})
	if got := ids(paged); !slices.Equal(got, ids(all)[1:3]) {
		t.Errorf("分页: %v", got)
	}
	long, _ := ListSessions(ListSessionsOptions{Dir: filepath.Join(f.work, strings.Repeat("deep", 30), strings.Repeat("path", 30))})
	if got := ids(long); !slices.Equal(got, []string{sidLongPath}) {
		t.Errorf("长目录: %v", got)
	}
}

func TestDeleteSession(t *testing.T) {
	f := loadFixtures(t)
	beta := filepath.Join(f.work, "beta")
	file := filepath.Join(f.projectDir(beta), sidTitles+".jsonl")
	if err := DeleteSession(sidTitles, SessionOptions{Dir: beta}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("会话文件还在")
	}
	if _, err := os.Stat(strings.TrimSuffix(file, ".jsonl")); !os.IsNotExist(err) {
		t.Errorf("会话目录还在")
	}
	if !deletionRecorded(file) {
		t.Errorf("没记下删除")
	}
	if err := DeleteSession(sidTitles, SessionOptions{}); err == nil || err.Error() != "Session "+sidTitles+" not found in any project directory" {
		t.Errorf("再删应报找不到: %v", err)
	}
	if err := DeleteSession("bad", SessionOptions{}); err == nil || err.Error() != "Invalid sessionId: bad" {
		t.Errorf("无效 id: %v", err)
	}
	if info, _ := GetSessionInfo(sidArchived, SessionOptions{}); info == nil {
		t.Errorf("别的会话不该受影响")
	}
}
