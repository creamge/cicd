// Package remoteops 提供跨平台（Linux / Windows）远端命令执行抽象。
// deployer 和 proxy 通过 RemoteShell 生成命令，避免硬编码 Linux 特定语法。
package remoteops

import (
	"fmt"
	"strings"
)

// RunFunc 远端命令执行函数签名（对应 SSHClient.Run）
type RunFunc func(cmd string) (string, error)

// RemoteShell 封装远端命令执行，根据 OS 自动生成正确的命令。
type RemoteShell struct {
	OS  string    // "linux" 或 "windows"
	Run RunFunc
}

// New 创建 RemoteShell。osType 为空时默认 "linux"。
func New(osType string, run RunFunc) *RemoteShell {
	if osType == "" {
		osType = "linux"
	}
	return &RemoteShell{OS: osType, Run: run}
}

// IsLinux 是否为 Linux 远端
func (r *RemoteShell) IsLinux() bool {
	return r.OS != "windows"
}

// MkdirAll 递归创建目录
func (r *RemoteShell) MkdirAll(dir string) (string, error) {
	if r.IsLinux() {
		return r.Run(fmt.Sprintf("mkdir -p %s", dir))
	}
	// Windows: mkdir 支持递归创建（cmd /c 保证在 cmd shell 下执行）
	return r.Run(fmt.Sprintf("mkdir %s 2>nul", dir))
}

// RemoveDir 递归删除目录
func (r *RemoteShell) RemoveDir(dir string) (string, error) {
	if r.IsLinux() {
		return r.Run(fmt.Sprintf("rm -rf %s", dir))
	}
	return r.Run(fmt.Sprintf("if exist %s rd /s /q %s", dir, dir))
}

// MovePath 移动/重命名文件或目录
func (r *RemoteShell) MovePath(src, dst string) (string, error) {
	if r.IsLinux() {
		return r.Run(fmt.Sprintf("mv %s %s", src, dst))
	}
	// Windows move: /Y 覆盖已有目标
	return r.Run(fmt.Sprintf("move /y %s %s >nul 2>&1", src, dst))
}

// FileExists 检查远端文件是否存在
func (r *RemoteShell) FileExists(path string) bool {
	if r.IsLinux() {
		_, err := r.Run(fmt.Sprintf("test -f %s", path))
		return err == nil
	}
	_, err := r.Run(fmt.Sprintf("if not exist %s exit /b 1", path))
	return err == nil
}

// DirExists 检查远端目录是否存在
func (r *RemoteShell) DirExists(path string) bool {
	if r.IsLinux() {
		_, err := r.Run(fmt.Sprintf("test -d %s", path))
		return err == nil
	}
	_, err := r.Run(fmt.Sprintf("if not exist %s\\ exit /b 1", path))
	return err == nil
}

// WriteFile 将内容写入远端文件。
// Linux 用 heredoc，Windows 用 echo 逐行写入（或 PowerShell Set-Content）。
func (r *RemoteShell) WriteFile(path, content, heredocTag string) (string, error) {
	if r.IsLinux() {
		// heredoc 单引号标记阻止 shell 展开变量（$host 等）
		return r.Run(fmt.Sprintf("cat > %s << '%s'\n%s\n%s", path, heredocTag, content, heredocTag))
	}
	// Windows: 用 PowerShell 写文件（处理多行和特殊字符）
	// 先用 base64 传输内容避免转义问题
	escaped := strings.ReplaceAll(content, "'", "''")
	return r.Run(fmt.Sprintf(
		`powershell -Command "$content = '%s'; [System.IO.File]::WriteAllText('%s', $content)"`,
		escaped, path))
}

// Symlink 创建符号链接
func (r *RemoteShell) Symlink(target, link string) (string, error) {
	if r.IsLinux() {
		return r.Run(fmt.Sprintf("ln -sf %s %s", target, link))
	}
	// Windows mklink（需管理员权限或 Developer Mode）
	return r.Run(fmt.Sprintf("mklink %s %s >nul 2>&1", link, target))
}

// CheckCommandExists 检查远端命令是否存在
func (r *RemoteShell) CheckCommandExists(name string) bool {
	if r.IsLinux() {
		_, err := r.Run(fmt.Sprintf("command -v %s >/dev/null 2>&1", name))
		return err == nil
	}
	_, err := r.Run(fmt.Sprintf("where %s >nul 2>&1", name))
	return err == nil
}

// RunDetached 后台执行命令（SSH 会话断开后进程继续运行）
func (r *RemoteShell) RunDetached(cmd, logPath string) (string, error) {
	if r.IsLinux() {
		if logPath == "" {
			logPath = "/tmp/deploy-bg.log"
		}
		// 去掉末尾的 &
		cmd = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(cmd), "&"))
		script := fmt.Sprintf("nohup sh -c %s </dev/null >>%s 2>&1 &", shellQuote(cmd), shellQuote(logPath))
		return r.Run(script)
	}
	// Windows: 用 start /B 后台运行
	if logPath == "" {
		logPath = "NUL"
	}
	return r.Run(fmt.Sprintf("start /B cmd /c %s > %s 2>&1", cmd, logPath))
}

// shellQuote Linux 风格单引号包裹（转义内部单引号）
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// CommandQuote 根据远端 OS 使用对应的引号包裹（用于 shell 命令中的字符串参数）
func (r *RemoteShell) CommandQuote(s string) string {
	if r.IsLinux() {
		return shellQuote(s)
	}
	// Windows: 用双引号包裹
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// SuppressStderr 返回将 stderr 重定向到空设备的后缀
func (r *RemoteShell) SuppressStderr() string {
	if r.IsLinux() {
		return " 2>/dev/null"
	}
	return " 2>nul"
}
