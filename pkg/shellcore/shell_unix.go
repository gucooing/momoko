//go:build unix

package shellcore

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	pty "github.com/aymanbagabas/go-pty"
)

// command 建伪终端里的命令。
func command(ptmx pty.Pty, path string, args []string) *pty.Cmd { return ptmx.Command(path, args...) }

// termEnv 终端里跑的程序都该有的环境：真彩色的 xterm；分页器一律换成 cat，长输出（git log、systemctl、man …）
// 整段打出来，由用户往上翻。
func termEnv() []string {
	return []string{"TERM=xterm-256color", "COLORTERM=truecolor", "PAGER=cat", "GIT_PAGER=cat", "SYSTEMD_PAGER=cat", "MANPAGER=cat"}
}

// detect 本机能开的 shell：用户的登录 shell（$SHELL）在前，再是 /etc/shells 里列的（系统自己记的能当登录 shell 的那些，
// 每次现读）；同一个程序（符号链接）只算一次，都没有时找 bash、sh。都按登录 shell 起（读 ~/.profile 之类，PATH 是新的）。
func detect() []Profile {
	var out []Profile
	seen := map[string]bool{}
	add := func(path string) {
		if !filepath.IsAbs(path) {
			return
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil || seen[real] {
			return
		}
		info, err := os.Stat(real)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			return
		}
		switch filepath.Base(real) {
		case "nologin", "false", "true":
			return
		}
		seen[real] = true
		out = append(out, Profile{ID: path, Name: filepath.Base(path), Path: path, Args: []string{"-l"}})
	}
	add(os.Getenv("SHELL"))
	if raw, err := os.ReadFile("/etc/shells"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				add(line)
			}
		}
	}
	if len(out) == 0 {
		for _, name := range []string{"bash", "sh"} {
			if path, ok := lookup(name); ok {
				add(path)
			}
		}
	}
	if len(out) == 0 {
		add("/bin/sh")
	}
	// 同名的（/bin/bash 和 /usr/local/bin/bash）显示路径才分得清
	count := map[string]int{}
	for _, p := range out {
		count[p.Name]++
	}
	for i := range out {
		if count[out[i].Name] > 1 {
			out[i].Name = out[i].Path
		}
	}
	return out
}

// terminate 先挂断 shell 所在的进程组（go-pty 让 shell 成为会话首进程，pgid=pid），收尾时间过了还在就强制结束。
func terminate(proc *os.Process, exited <-chan struct{}) {
	if proc == nil {
		return
	}
	_ = syscall.Kill(-proc.Pid, syscall.SIGHUP)
	select {
	case <-exited:
	case <-time.After(killGrace):
		_ = syscall.Kill(-proc.Pid, syscall.SIGKILL)
	}
}
