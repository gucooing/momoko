package claudesdk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// 与官方 Agent SDK 逐个对照：设了 CLAUDE_AGENT_SDK_DIR（指向 node_modules/@anthropic-ai/claude-agent-sdk）且有 node 时运行。
// 先把配置目录里的 projects 复制成快照（保留修改时间），两边都读快照，免得正在写的会话两次读到的不一样；删除只在临时副本上做。

// officialCall 一次调用：命令与参数同 testdata/official.mjs。
type officialCall struct {
	Cmd  string         `json:"cmd"`
	Args map[string]any `json:"args"`
}

// officialResult 调用结果：值或错误信息。
type officialResult struct {
	Value json.RawMessage `json:"value,omitempty"`
	Error *string         `json:"error,omitempty"`
}

func requireOfficial(t *testing.T) (node, sdk string) {
	t.Helper()
	sdk = os.Getenv("CLAUDE_AGENT_SDK_DIR")
	if sdk == "" {
		t.Skip("CLAUDE_AGENT_SDK_DIR 未设置")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("没有 node")
	}
	return node, sdk
}

// runOfficial 在一个 node 进程里依次跑这些调用。
func runOfficial(t *testing.T, node, sdk, config string, calls []officialCall) []officialResult {
	t.Helper()
	in, _ := json.Marshal(calls)
	cmd := exec.Command(node, filepath.Join("testdata", "official.mjs"), sdk, "batch")
	cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+config, "CLAUDE_CODE_PROJECT_DIR_NAME=")
	cmd.Stdin = bytes.NewReader(in)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, stderr.String())
	}
	var res []officialResult
	if err := json.Unmarshal(out, &res); err != nil || len(res) != len(calls) {
		t.Fatalf("node 输出解析失败: %v", err)
	}
	return res
}

// runGo 用这个包跑同一个调用。
func runGo(c officialCall) officialResult {
	str := func(k string) string { s, _ := c.Args[k].(string); return s }
	num := func(k string) int {
		switch v := c.Args[k].(type) {
		case int:
			return v
		case float64:
			return int(v)
		}
		return 0
	}
	flag := func(k string) *bool {
		if b, ok := c.Args[k].(bool); ok {
			return &b
		}
		return nil
	}
	var v any
	var err error
	switch c.Cmd {
	case "list":
		v, err = ListSessions(ListSessionsOptions{Dir: str("dir"), Limit: num("limit"), Offset: num("offset"), IncludeWorktrees: flag("includeWorktrees"), IncludeProgrammatic: flag("includeProgrammatic")})
	case "info":
		v, err = GetSessionInfo(str("id"), SessionOptions{Dir: str("dir")})
	case "messages":
		sys, _ := c.Args["includeSystemMessages"].(bool)
		v, err = GetSessionMessages(str("id"), GetSessionMessagesOptions{Dir: str("dir"), Limit: num("limit"), Offset: num("offset"), IncludeSystemMessages: sys})
	case "subagents":
		v, err = ListSubagents(str("id"), SessionOptions{Dir: str("dir")})
	case "subagent":
		v, err = GetSubagentMessages(str("id"), str("agentId"), GetSessionMessagesOptions{Dir: str("dir"), Limit: num("limit"), Offset: num("offset")})
	case "delete":
		err = DeleteSession(str("id"), SessionOptions{Dir: str("dir")})
		v = true
	}
	if err != nil {
		msg := err.Error()
		return officialResult{Error: &msg}
	}
	b, _ := json.Marshal(v)
	return officialResult{Value: b}
}

// compareResults 两边结果的第一处不同；相同时为空。
func compareResults(want, got officialResult) string {
	if want.Error != nil || got.Error != nil {
		if want.Error == nil || got.Error == nil || *want.Error != *got.Error {
			return fmt.Sprintf("错误不同: 官方 %v, Go %v", deref(want.Error), deref(got.Error))
		}
		return ""
	}
	var a, b any
	if err := json.Unmarshal(want.Value, &a); err != nil {
		return "官方结果解析失败: " + err.Error()
	}
	if err := json.Unmarshal(got.Value, &b); err != nil {
		return "Go 结果解析失败: " + err.Error()
	}
	return jsonDiff("", a, b)
}

func deref(s *string) string {
	if s == nil {
		return "<无>"
	}
	return *s
}

// jsonDiff 两个 JSON 值的第一处不同：路径、官方的值、Go 的值。
func jsonDiff(path string, a, b any) string {
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok {
			return mismatch(path, a, b)
		}
		keys := make([]string, 0, len(av)+len(bv))
		for k := range av {
			keys = append(keys, k)
		}
		for k := range bv {
			if _, ok := av[k]; !ok {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			x, okA := av[k]
			y, okB := bv[k]
			if !okA || !okB {
				return mismatch(path+"."+k, presence(x, okA), presence(y, okB))
			}
			if d := jsonDiff(path+"."+k, x, y); d != "" {
				return d
			}
		}
		return ""
	case []any:
		bv, ok := b.([]any)
		if !ok {
			return mismatch(path, a, b)
		}
		for i := 0; i < min(len(av), len(bv)); i++ {
			if d := jsonDiff(fmt.Sprintf("%s[%d]", path, i), av[i], bv[i]); d != "" {
				return d
			}
		}
		if len(av) != len(bv) {
			return fmt.Sprintf("%s: 长度 官方 %d, Go %d", orRoot(path), len(av), len(bv))
		}
		return ""
	}
	if a != b {
		return mismatch(path, a, b)
	}
	return ""
}

func presence(v any, ok bool) any {
	if !ok {
		return "<没有>"
	}
	return v
}

func orRoot(p string) string {
	if p == "" {
		return "(根)"
	}
	return p
}

func mismatch(path string, a, b any) string {
	return fmt.Sprintf("%s: 官方 %s, Go %s", orRoot(path), short(a), short(b))
}

func short(v any) string {
	b, _ := json.Marshal(v)
	if s, ok := v.(string); ok && s == "<没有>" {
		return s
	}
	if len(b) > 160 {
		return string(b[:160]) + "…"
	}
	return string(b)
}

// copyTree 复制目录，保留文件的修改时间。
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		return os.Chtimes(target, fi.ModTime(), fi.ModTime())
	})
}

// snapshotConfig 把真实配置目录的 projects 复制到临时目录，返回这个临时配置目录。
func snapshotConfig(t *testing.T) (real, snap string) {
	t.Helper()
	real = ConfigDir()
	snap = t.TempDir()
	if err := copyTree(filepath.Join(real, "projects"), filepath.Join(snap, "projects")); err != nil {
		t.Fatalf("复制会话记录: %v", err)
	}
	return real, snap
}

// sessionOnDisk 快照里的一个会话。
type sessionOnDisk struct {
	id, project, path string
	size              int64
	agents            []string
}

// sessionsIn 配置目录里的全部会话（按项目目录、文件名排序）。
func sessionsIn(t *testing.T, config string) []sessionOnDisk {
	t.Helper()
	root := filepath.Join(config, "projects")
	projects, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("读 projects: %v", err)
	}
	var out []sessionOnDisk
	for _, p := range projects {
		if !p.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(root, p.Name()))
		for _, f := range files {
			id, ok := strings.CutSuffix(f.Name(), ".jsonl")
			if !ok || !validSessionID(id) {
				continue
			}
			fi, _ := f.Info()
			s := sessionOnDisk{id: id, project: p.Name(), path: filepath.Join(root, p.Name(), f.Name()), size: fi.Size()}
			_ = filepath.WalkDir(filepath.Join(root, p.Name(), id, "subagents"), func(q string, d os.DirEntry, err error) error {
				if err == nil && d.Type().IsRegular() && strings.HasPrefix(d.Name(), "agent-") && strings.HasSuffix(d.Name(), ".jsonl") {
					s.agents = append(s.agents, jsIDSlice(d.Name()))
				}
				return nil
			})
			out = append(out, s)
		}
	}
	return out
}

// TestOfficialRead 读会话的五个函数在本机全部会话上与官方结果一致。
func TestOfficialRead(t *testing.T) {
	node, sdk := requireOfficial(t)
	_, snap := snapshotConfig(t)
	compareWithOfficial(t, node, sdk, snap)
}

// TestOfficialFixtures 读会话的五个函数在测试会话（各种少见情形、超过 5 MiB 的文件）上与官方结果一致。
func TestOfficialFixtures(t *testing.T) {
	node, sdk := requireOfficial(t)
	f := newFixtures(t)
	f.writeSmall()
	f.writeBig()
	compareWithOfficial(t, node, sdk, f.config)
}

// compareWithOfficial 对配置目录里的每个会话，两边各跑一遍各种调用，逐个比较。
func compareWithOfficial(t *testing.T, node, sdk, config string) {
	t.Helper()
	snap := config
	t.Setenv("CLAUDE_CONFIG_DIR", snap)
	t.Setenv("CLAUDE_CODE_PROJECT_DIR_NAME", "")
	sessions := sessionsIn(t, snap)
	agents := 0
	for _, s := range sessions {
		agents += len(s.agents)
	}
	t.Logf("%d 个会话，%d 个子 Agent 记录", len(sessions), agents)

	first := []officialCall{
		{Cmd: "list", Args: map[string]any{}},
		{Cmd: "list", Args: map[string]any{"includeProgrammatic": false}},
		{Cmd: "list", Args: map[string]any{"limit": 3, "offset": 2}},
	}
	for _, s := range sessions {
		first = append(first, officialCall{Cmd: "info", Args: map[string]any{"id": s.id}})
	}
	firstRes := runOfficial(t, node, sdk, snap, first)
	cwds := map[string]string{}
	for i, s := range sessions {
		var info struct {
			Cwd string `json:"cwd"`
		}
		_ = json.Unmarshal(firstRes[3+i].Value, &info)
		cwds[s.id] = info.Cwd
	}

	var second []officialCall
	var dirs []string
	for _, s := range sessions {
		id := map[string]any{"id": s.id}
		with := func(kv ...any) map[string]any {
			m := map[string]any{"id": s.id}
			for i := 0; i+1 < len(kv); i += 2 {
				m[kv[i].(string)] = kv[i+1]
			}
			return m
		}
		second = append(second,
			officialCall{Cmd: "messages", Args: id},
			officialCall{Cmd: "messages", Args: with("includeSystemMessages", true)},
			officialCall{Cmd: "messages", Args: with("limit", 4, "offset", 3)},
			officialCall{Cmd: "subagents", Args: id},
		)
		for _, a := range s.agents {
			second = append(second, officialCall{Cmd: "subagent", Args: with("agentId", a)})
		}
		if cwd := cwds[s.id]; cwd != "" {
			second = append(second,
				officialCall{Cmd: "info", Args: with("dir", cwd)},
				officialCall{Cmd: "messages", Args: with("dir", cwd, "limit", 2, "offset", -3)},
				officialCall{Cmd: "subagents", Args: with("dir", cwd)},
			)
			if !slices.Contains(dirs, cwd) {
				dirs = append(dirs, cwd)
			}
		}
	}
	for _, d := range dirs {
		second = append(second,
			officialCall{Cmd: "list", Args: map[string]any{"dir": d}},
			officialCall{Cmd: "list", Args: map[string]any{"dir": d, "includeWorktrees": false, "includeProgrammatic": false}},
			officialCall{Cmd: "list", Args: map[string]any{"dir": d, "limit": 2, "offset": 1}},
		)
	}
	second = append(second,
		officialCall{Cmd: "messages", Args: map[string]any{"id": "not-a-uuid"}},
		officialCall{Cmd: "info", Args: map[string]any{"id": "00000000-0000-4000-8000-000000000000"}},
		officialCall{Cmd: "subagent", Args: map[string]any{"id": "00000000-0000-4000-8000-000000000000", "agentId": "x"}},
	)
	secondRes := runOfficial(t, node, sdk, snap, second)

	calls := append(first, second...)
	results := append(firstRes, secondRes...)
	counts := map[string][2]int{}
	for i, c := range calls {
		got := runGo(c)
		n := counts[c.Cmd]
		n[0]++
		if d := compareResults(results[i], got); d != "" {
			n[1]++
			args, _ := json.Marshal(c.Args)
			t.Errorf("%s %s: %s", c.Cmd, args, d)
		}
		counts[c.Cmd] = n
	}
	for _, cmd := range []string{"list", "info", "messages", "subagents", "subagent"} {
		t.Logf("%-9s 对照 %d 次，不同 %d 次", cmd, counts[cmd][0], counts[cmd][1])
	}
}

// fileTree 目录下的全部路径（目录带 / 结尾），排好序。
func fileTree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == root {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			rel += "/"
		}
		out = append(out, rel)
		return nil
	})
	sort.Strings(out)
	return out
}

// TestOfficialDelete 在临时副本上删会话，每一步之后两边的文件都一样：删记录文件、会话目录、被替换下来的副本和旧目录；
// 记录文件删掉后再出现的会话目录由下一次删除清掉；再删报“找不到”；会话 id 不对时报同样的错。
func TestOfficialDelete(t *testing.T) {
	node, sdk := requireOfficial(t)
	sessions := sessionsIn(t, ConfigDir())
	var withDir, plain *sessionOnDisk
	for i := range sessions {
		s := &sessions[i]
		if _, err := os.Stat(filepath.Join(filepath.Dir(s.path), s.id)); err == nil {
			if withDir == nil || s.size < withDir.size {
				withDir = s
			}
		} else if plain == nil || s.size < plain.size {
			plain = s
		}
	}
	for _, c := range []struct {
		name    string
		s       *sessionOnDisk
		withCwd bool
	}{{"带会话目录", withDir, false}, {"按目录找", plain, true}} {
		if c.s == nil {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			put := func(config string, rel ...string) {
				p := filepath.Join(append([]string{config, "projects", c.s.project}, rel...)...)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			mk := func() string {
				d := t.TempDir()
				if err := copyTree(filepath.Join(ConfigDir(), "projects", c.s.project), filepath.Join(d, "projects", c.s.project)); err != nil {
					t.Fatal(err)
				}
				put(d, c.s.id+".jsonl.superseded-rc-1")
				put(d, c.s.id+".superseded-2", "old.txt")
				return d
			}
			nodeDir, goDir := mk(), mk()
			args := map[string]any{"id": c.s.id}
			if c.withCwd {
				info := runOfficial(t, node, sdk, nodeDir, []officialCall{{Cmd: "info", Args: map[string]any{"id": c.s.id}}})
				var v struct {
					Cwd string `json:"cwd"`
				}
				_ = json.Unmarshal(info[0].Value, &v)
				args["dir"] = v.Cwd
			}
			steps := []struct {
				name   string
				before func(config string)
				call   officialCall
			}{
				{"删除", nil, officialCall{Cmd: "delete", Args: args}},
				{"清理剩下的目录", func(d string) { put(d, c.s.id, "subagents", "late.jsonl") }, officialCall{Cmd: "delete", Args: args}},
				{"再删", nil, officialCall{Cmd: "delete", Args: args}},
				{"id 不对", nil, officialCall{Cmd: "delete", Args: map[string]any{"id": "bad id"}}},
			}
			for _, st := range steps {
				if st.before != nil {
					st.before(nodeDir)
					st.before(goDir)
				}
				want := runOfficial(t, node, sdk, nodeDir, []officialCall{st.call})[0]
				t.Setenv("CLAUDE_CONFIG_DIR", goDir)
				t.Setenv("CLAUDE_CODE_PROJECT_DIR_NAME", "")
				got := runGo(st.call)
				if d := compareResults(want, got); d != "" {
					t.Errorf("%s: %s", st.name, d)
				}
				a, b := fileTree(t, nodeDir), fileTree(t, goDir)
				if !slices.Equal(a, b) {
					t.Errorf("%s 后文件不同:\n官方 %v\nGo   %v", st.name, a, b)
				}
				t.Logf("%s: 值 %s 错误 %s，剩 %d 项", st.name, want.Value, deref(want.Error), len(b))
			}
		})
	}
}
