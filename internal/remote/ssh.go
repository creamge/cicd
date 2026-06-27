package remote

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"cicd/internal/config"

	"golang.org/x/crypto/ssh"
)

// SSHClient 封装 SSH 连接
type SSHClient struct {
	client *ssh.Client
}

// NewClient 创建 SSH 连接
func NewClient(server config.Server) (*SSHClient, error) {
	port := server.Port
	if port == 0 {
		port = 22
	}

	var authMethods []ssh.AuthMethod

	// 优先私钥认证
	if server.SSHKey != "" {
		keyPath := expandHome(server.SSHKey)
		keyBytes, err := os.ReadFile(keyPath)
		if err != nil {
			return nil, fmt.Errorf("read ssh key %s: %w", keyPath, err)
		}
		signer, err := ssh.ParsePrivateKey(keyBytes)
		if err != nil {
			return nil, fmt.Errorf("parse ssh key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}

	// 密码认证作为兜底
	if server.Password != "" {
		authMethods = append(authMethods, ssh.Password(server.Password))
	}

	if len(authMethods) == 0 {
		return nil, fmt.Errorf("no authentication method: set ssh_key or password")
	}

	sshConfig := &ssh.ClientConfig{
		User:            server.User,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 已知安全 debt：第一版不校验 host key（中间人风险）；生产应在远端预置 known_hosts 并改用已知 key 校验，见 docs/usage.md
		Timeout:         30 * time.Second,
	}

	addr := net.JoinHostPort(server.Host, strconv.Itoa(port))
	client, err := ssh.Dial("tcp", addr, sshConfig)
	if err != nil {
		return nil, fmt.Errorf("ssh dial %s: %w", addr, err)
	}

	// 启动 SSH 心跳保活：每 15 秒发送一次 keepalive 请求，
	// 防止大文件传输过程中连接被防火墙/路由器超时断开。
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
			if err != nil {
				return
			}
		}
	}()

	return &SSHClient{client: client}, nil
}

// Run 在远端执行命令，返回 stdout
func (c *SSHClient) Run(cmd string) (string, error) {
	session, err := c.client.NewSession()
	if err != nil {
		return "", fmt.Errorf("create ssh session: %w", err)
	}
	defer session.Close()

	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr

	if err := session.Run(cmd); err != nil {
		return stdout.String(), fmt.Errorf("ssh run: %w\nstderr: %s", err, stderr.String())
	}

	return stdout.String(), nil
}

// RunDetached 在远端以后台方式执行命令，确保 SSH 会话不被挂起。
// 关键：后台进程必须重定向 stdin/stdout/stderr 并脱离会话，否则 session.Run()
// 会一直等待 stdio pipe 关闭而永久阻塞（典型场景：start_cmd 的 "nohup ... &"）。
// cmd 末尾的 '&' 会被自动裁掉；logPath 为空时默认 /tmp/deploy-bg.log。
// 当 osType 为 "windows" 时使用 start /B 方式后台执行。
func (c *SSHClient) RunDetached(cmd, logPath string) (string, error) {
	cmd = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(cmd), "&"))
	if logPath == "" {
		logPath = "/tmp/deploy-bg.log"
	}

	// 通过 uname 检测 OS（简单判断：有 uname → Linux，没有 → 尝试 Windows）
	isLinux := true
	if _, err := c.Run("uname -s 2>/dev/null"); err != nil {
		isLinux = false
	}

	if isLinux {
		// nohup + 重定向三端 + 后台：父 shell 命令立即返回，session.Run 不阻塞
		script := fmt.Sprintf("nohup sh -c %s </dev/null >>%s 2>&1 &", ShellSingleQuote(cmd), ShellSingleQuote(logPath))
		return c.Run(script)
	}

	// Windows: start /B 后台执行
	if logPath == "/tmp/deploy-bg.log" {
		logPath = "NUL"
	}
	return c.Run(fmt.Sprintf("start /B cmd /c %s > %s 2>&1", cmd, logPath))
}

// ShellSingleQuote 用单引号包裹字符串并转义内部单引号（安全拼接到远端 shell 命令）。
// 导出供 deployer 等外部包使用，确保所有拼入 shell 命令的配置值都经过转义。
func ShellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// RunStream 在远端执行命令，stdout/stderr 实时输出到 writer
func (c *SSHClient) RunStream(cmd string, stdout, stderr io.Writer) error {
	session, err := c.client.NewSession()
	if err != nil {
		return fmt.Errorf("create ssh session: %w", err)
	}
	defer session.Close()

	session.Stdout = stdout
	session.Stderr = stderr

	return session.Run(cmd)
}

// Close 关闭连接
func (c *SSHClient) Close() error {
	return c.client.Close()
}

// GetClient 返回底层 ssh.Client（供 SFTP 等使用）
func (c *SSHClient) GetClient() *ssh.Client {
	return c.client
}

// DetectOS 探测远端操作系统。返回 "linux" 或 "windows"。
// 优先执行 uname -s 判断 Linux，再执行 ver 判断 Windows。
// 探测失败时默认返回 "linux"。
func DetectOS(run func(string) (string, error)) string {
	// 尝试 Linux
	if out, err := run("uname -s 2>/dev/null"); err == nil {
		s := strings.TrimSpace(out)
		if s != "" {
			return "linux"
		}
	}
	// 尝试 Windows
	if out, err := run("ver 2>nul"); err == nil {
		if strings.Contains(out, "Windows") {
			return "windows"
		}
	}
	return "linux"
}

// expandHome 展开 ~ 到 home 目录
func expandHome(path string) string {
	if path == "" {
		return path
	}
	if path[0] == '~' {
		home, err := os.UserHomeDir()
		if err == nil {
			return home + path[1:]
		}
	}
	return path
}
