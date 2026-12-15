//go:build windows

package shellcore

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	pty "github.com/aymanbagabas/go-pty"
	"golang.org/x/sys/windows/registry"

	"momoko/pkg/agentproc"
	"momoko/pkg/sysenv"
)

// command 建伪终端里的命令；.cmd / .bat 脚本（npm 装的命令多是这样）交给 cmd.exe。
func command(ptmx pty.Pty, path string, args []string) *pty.Cmd {
	if shell, line, ok := agentproc.ScriptCommandLine(path, args); ok {
		cmd := ptmx.Command(shell)
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
		return cmd
	}
	return ptmx.Command(path, args...)
}

// noPagerScript 长输出不分页，整段打出来由用户往上翻：Windows PowerShell 的 help 走 more 函数 → more.com，
// PowerShell 7 的 help 直接调 more.com，都按窗口高度一屏一屏停。会话开头把两者换成直通。
const noPagerScript = `function global:more { param([string[]]$paths) if ($paths) { Get-Content $paths } else { $input } }; ` +
	`function global:more.com { $input }`

// termEnv 终端里跑的程序都该有的环境：git 不开分页（GIT_PAGER=cat 时 git 直接输出，不会真去找 cat）。
func termEnv() []string { return []string{"GIT_PAGER=cat"} }

// detect 本机能开的终端，照 Windows Terminal、JetBrains 找的那几种：PowerShell 7（另装的）、Windows PowerShell、
// 命令提示符、Git Bash、装了的 WSL 发行版。都在现在的 PATH 和环境变量里找（Momoko 启动后装的也算）；
// go-pty 在 Windows 下不查 PATH，这里一律解析成绝对路径。默认的是排在最前的那个（有 PowerShell 7 就是它）。
func detect() []Profile {
	env := currentEnv()
	var out []Profile
	ps := []string{"-NoLogo", "-NoExit", "-Command", noPagerScript}
	if path, ok := pwsh(env); ok {
		out = append(out, Profile{ID: "pwsh", Name: "PowerShell", Path: path, Args: ps})
	}
	if path, ok := lookup("powershell.exe"); ok {
		out = append(out, Profile{ID: "powershell", Name: "Windows PowerShell", Path: path, Args: ps})
	}
	if path, ok := cmdExe(env); ok {
		out = append(out, Profile{ID: "cmd", Name: "Command Prompt", Path: path})
	}
	if path, ok := gitBash(env); ok {
		// CHERE_INVOKING：登录脚本不切到主目录，留在打开的目录
		out = append(out, Profile{ID: "git-bash", Name: "Git Bash", Path: path, Args: []string{"--login", "-i"}, Env: []string{"CHERE_INVOKING=1"}})
	}
	if wsl, ok := lookup("wsl.exe"); ok {
		for _, name := range wslDistros() {
			out = append(out, Profile{ID: "wsl:" + name, Name: name + " (WSL)", Path: wsl, Args: []string{"-d", name}})
		}
	}
	return out
}

// currentEnv 现在的环境变量（见 pkg/sysenv），变量名统一成大写。
func currentEnv() map[string]string {
	out := map[string]string{}
	for _, kv := range sysenv.Environ() {
		if name, value, ok := strings.Cut(kv, "="); ok && name != "" {
			out[strings.ToUpper(name)] = value
		}
	}
	return out
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// pwsh PowerShell 7：PATH 里的 pwsh.exe，没有就找 Program Files\PowerShell 下版本最高的那个。
func pwsh(env map[string]string) (string, bool) {
	if path, ok := lookup("pwsh.exe"); ok {
		return path, true
	}
	matches, _ := filepath.Glob(filepath.Join(env["PROGRAMFILES"], "PowerShell", "*", "pwsh.exe"))
	slices.SortFunc(matches, func(a, b string) int {
		va, _ := strconv.Atoi(filepath.Base(filepath.Dir(a)))
		vb, _ := strconv.Atoi(filepath.Base(filepath.Dir(b)))
		return vb - va
	})
	if len(matches) > 0 && env["PROGRAMFILES"] != "" {
		return matches[0], true
	}
	return "", false
}

// cmdExe 命令提示符：COMSPEC，没有就是系统目录里的 cmd.exe。
func cmdExe(env map[string]string) (string, bool) {
	if c := env["COMSPEC"]; c != "" && isFile(c) {
		return c, true
	}
	if path, ok := lookup("cmd.exe"); ok {
		return path, true
	}
	path := filepath.Join(env["SYSTEMROOT"], "System32", "cmd.exe")
	return path, env["SYSTEMROOT"] != "" && isFile(path)
}

// gitBash Git for Windows 带的 bash（<安装目录>\bin\bash.exe，会先设好 MSYS 的环境）。安装目录依次看：Git for Windows
// 自己在注册表里记的 InstallPath，PATH 里的 git.exe 往上几层（cmd\git.exe、mingw64\bin\git.exe 都有），默认的安装位置。
func gitBash(env map[string]string) (string, bool) {
	var roots []string
	for _, hive := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		if k, err := registry.OpenKey(hive, `SOFTWARE\GitForWindows`, registry.QUERY_VALUE); err == nil {
			if dir, _, err := k.GetStringValue("InstallPath"); err == nil && dir != "" {
				roots = append(roots, dir)
			}
			k.Close()
		}
	}
	if git, ok := lookup("git.exe"); ok {
		for dir, i := filepath.Dir(git), 0; i < 3; dir, i = filepath.Dir(dir), i+1 {
			roots = append(roots, filepath.Dir(dir))
		}
	}
	for _, key := range []string{"PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"} {
		if base := env[key]; base != "" {
			sub := "Git"
			if key == "LOCALAPPDATA" {
				sub = filepath.Join("Programs", "Git")
			}
			roots = append(roots, filepath.Join(base, sub))
		}
	}
	for _, root := range roots {
		if path := filepath.Join(root, "bin", "bash.exe"); isFile(path) {
			return path, true
		}
	}
	return "", false
}

// wslDistros 装了的 WSL 发行版（注册表里 WSL 自己记的，和 wsl -l 一样），Docker Desktop 自用的那两个不算。
func wslDistros() []string {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Lxss`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer key.Close()
	ids, err := key.ReadSubKeyNames(0)
	if err != nil {
		return nil
	}
	var out []string
	for _, id := range ids {
		sub, err := registry.OpenKey(key, id, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, err := sub.GetStringValue("DistributionName")
		sub.Close()
		if err == nil && name != "" && !strings.HasPrefix(name, "docker-desktop") {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// terminate 结束 shell；关闭 ConPTY 也会让挂在同一控制台上的子进程退出。
func terminate(proc *os.Process, exited <-chan struct{}) {
	if proc == nil {
		return
	}
	select {
	case <-exited:
	default:
		_ = proc.Kill()
	}
}
