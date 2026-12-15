// Package shellcore 在本机伪终端里启动命令：本机能开的几种终端（shell）每次按现在的环境找，装了新的不用重启 Momoko；
// 起进程用的环境变量也是现在的（见 pkg/sysenv）。
package shellcore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	pty "github.com/aymanbagabas/go-pty"

	"momoko/pkg/agentsandbox"
	"momoko/pkg/sysenv"
)

const (
	defaultCols = 120
	defaultRows = 32
	// killGrace 结束时给 shell 收尾的时间，过了还在就强制结束。
	killGrace = 2 * time.Second
)

// Spec 在伪终端里跑的一条命令。
type Spec struct {
	// Path 可执行文件的绝对路径（Windows 上的 .cmd / .bat 交给 cmd.exe）。
	Path string
	// Args 参数，不含命令本身。
	Args []string
	Dir  string
	// Env 完整的环境（KEY=VALUE）。
	Env []string
	// Sandbox 不为空时这条命令（连同它的子进程）在沙箱里跑：只有 Linux 做得到，见 pkg/agentsandbox。
	Sandbox *agentsandbox.Config
}

// Profile 本机能开的一种终端。
type Profile struct {
	// ID 选它时用的名字（同一台机器上不变）
	ID string
	// Name 显示的名字（Windows PowerShell、Git Bash、Ubuntu (WSL)、zsh……）
	Name string
	Path string
	Args []string
	// Env 这种终端另外要的环境变量（KEY=VALUE）
	Env []string
	// Default 没指定时开的那一种
	Default bool
}

// Profiles 本机现在能开的终端，默认的在最前。每次调用都重新找。
func Profiles() []Profile {
	list := detect()
	if len(list) > 0 {
		list[0].Default = true
	}
	return list
}

// Shell 在 dir 里启动 id 这种终端（空为默认的那种）；dir 为空时用主目录，不为空时必须是存在的目录的绝对路径。
// 环境变量用现在的（Momoko 启动后装的工具、改的变量都在），不是 Momoko 启动那一刻的。
func Shell(dir, id string) (Spec, Profile, error) {
	cwd, err := resolveDir(dir)
	if err != nil {
		return Spec{}, Profile{}, err
	}
	list := Profiles()
	for _, p := range list {
		if p.ID == id || (id == "" && p.Default) {
			env := append(append(sysenv.Environ(), termEnv()...), p.Env...)
			return Spec{Path: p.Path, Args: p.Args, Dir: cwd, Env: env}, p, nil
		}
	}
	if id == "" {
		return Spec{}, Profile{}, errors.New("这台机器上没有找到能用的终端")
	}
	return Spec{}, Profile{}, fmt.Errorf("这台机器上没有找到终端 %s", id)
}

// lookup 在新起进程用的 PATH（现在的，见 pkg/sysenv）里找一个命令。
func lookup(name string) (string, bool) {
	for _, dir := range sysenv.Path() {
		if path, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return path, true
		}
	}
	return "", false
}

// Process 伪终端里正在运行的命令。
type Process struct {
	ptmx  pty.Pty
	proc  *os.Process
	done  chan struct{}
	close sync.Once
	// 伪终端只能关一次：Windows 上第二次 ClosePseudoConsole 会因句柄无效直接让进程崩溃
	closePty sync.Once
}

// Start 在新的伪终端里启动 spec。
func Start(spec Spec) (*Process, error) {
	ptmx, err := pty.New()
	if err != nil {
		return nil, fmt.Errorf("创建伪终端失败: %w", err)
	}
	proc, wait, err := start(ptmx, spec)
	if err != nil {
		_ = ptmx.Close()
		return nil, fmt.Errorf("启动 %s 失败: %w", filepath.Base(spec.Path), err)
	}
	_ = ptmx.Resize(defaultCols, defaultRows)
	p := &Process{ptmx: ptmx, proc: proc, done: make(chan struct{})}
	go func() {
		_ = wait()
		close(p.done)
		// 程序退了，伪终端的读端随之结束
		p.shutPty()
	}()
	return p, nil
}

func (p *Process) Read(b []byte) (int, error)  { return p.ptmx.Read(b) }
func (p *Process) Write(b []byte) (int, error) { return p.ptmx.Write(b) }
func (p *Process) Resize(cols, rows int) error { return p.ptmx.Resize(cols, rows) }
func (p *Process) Done() <-chan struct{}       { return p.done }

// Close 结束命令（Unix 下连同它的进程组），关闭伪终端。
func (p *Process) Close() {
	p.close.Do(func() {
		terminate(p.proc, p.done)
		p.shutPty()
	})
}

func (p *Process) shutPty() {
	p.closePty.Do(func() { _ = p.ptmx.Close() })
}

// start 起命令：要进沙箱的交给 startSandboxed（只有 Linux），别的用 go-pty 起。
func start(ptmx pty.Pty, spec Spec) (*os.Process, func() error, error) {
	if spec.Sandbox != nil {
		return startSandboxed(ptmx, spec)
	}
	cmd := command(ptmx, spec.Path, spec.Args)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	configureCmd(cmd)
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	return cmd.Process, cmd.Wait, nil
}

// resolveDir 指定的起始目录要是存在的目录的绝对路径；没指定就用主目录。
func resolveDir(dir string) (string, error) {
	if dir == "" {
		return os.UserHomeDir()
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("打不开目录 %s：不是绝对路径", dir)
	}
	dir = filepath.Clean(dir)
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("打不开目录 %s：目录不存在", dir)
	case err != nil:
		return "", fmt.Errorf("打不开目录 %s：%w", dir, err)
	case !info.IsDir():
		return "", fmt.Errorf("打不开目录 %s：不是目录", dir)
	}
	return dir, nil
}
