package remote

import (
	"io"

	"golang.org/x/crypto/ssh"
)

// CommandRunner 是远程命令执行的能力契约。
// SSHClient 自动满足此接口；测试中可用 MockRunner 替换。
// deployer 和 pipeline 依赖此接口而非具体 *SSHClient，从而解耦网络 I/O。
type CommandRunner interface {
	// Run 在远端执行命令，返回 stdout（失败时 stderr 一并返回）。
	Run(cmd string) (string, error)
	// RunDetached 在远端以后台方式执行命令，不阻塞当前 SSH 会话。
	RunDetached(cmd, logPath string) (string, error)
	// Close 释放底层 SSH 连接。
	Close() error
}

// SSHConnProvider 提供 SSH 底层连接的能力契约。
// transport（SFTP / docker save|load）依赖此接口而非具体 *SSHClient。
// 这让 transport 的文件传输逻辑在测试中可注入 MockConnProvider。
type SSHConnProvider interface {
	// GetClient 返回底层 ssh.Client（SFTP 通道需要）。
	GetClient() *ssh.Client
	// RunStream 流式执行命令（docker save|load 管道传输需要）。
	RunStream(cmd string, stdout, stderr io.Writer) error
}

// 编译期断言：SSHClient 同时满足两个接口。
var (
	_ CommandRunner   = (*SSHClient)(nil)
	_ SSHConnProvider = (*SSHClient)(nil)
)
