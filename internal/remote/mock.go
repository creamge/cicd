package remote

import (
	"fmt"
	"io"
	"sync"

	"golang.org/x/crypto/ssh"
)

// MockRunner 是 CommandRunner 的测试替身。
// 它记录所有收到的命令，并按预设规则返回输出或错误。
// 用法：
//   m := &MockRunner{}
//   m.SetResponse("pkill", "", nil)      // 匹配到 pkill 的命令返回空输出
//   m.ErrorOn("docker run", fmt.Errorf("...")) // 匹配到 docker run 返回错误
//   deployer.Deploy(ctx, dc, m)
//   got := m.Commands()                   // 断言收到的命令序列
type MockRunner struct {
	mu       sync.Mutex
	commands []string
	// responders: key 是子串匹配，按插入顺序匹配，首个命中生效。
	// 未命中时默认返回 ("", nil)。
	responders []mockResponder
	closed     bool
}

type mockResponder struct {
	substr string
	out    string
	err    error
}

// SetResponse 设置匹配 substr 的命令返回指定输出（err 为 nil）。
func (m *MockRunner) SetResponse(substr, out string) *MockRunner {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.responders = append(m.responders, mockResponder{substr: substr, out: out})
	return m
}

// SetError 设置匹配 substr 的命令返回指定错误。
func (m *MockRunner) SetError(substr string, err error) *MockRunner {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.responders = append(m.responders, mockResponder{substr: substr, err: err})
	return m
}

// Run 实现 CommandRunner。
func (m *MockRunner) Run(cmd string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.commands = append(m.commands, cmd)
	for _, r := range m.responders {
		if containsSubstr(cmd, r.substr) {
			return r.out, r.err
		}
	}
	return "", nil
}

// RunDetached 实现 CommandRunner。默认行为与 Run 相同（记录命令）。
func (m *MockRunner) RunDetached(cmd, logPath string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.commands = append(m.commands, "DETACHED:"+cmd)
	for _, r := range m.responders {
		if containsSubstr(cmd, r.substr) {
			return r.out, r.err
		}
	}
	return "", nil
}

// Close 实现 CommandRunner。
func (m *MockRunner) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return nil
}

// Closed 返回 Close 是否被调用。
func (m *MockRunner) Closed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

// Commands 返回收到的命令列表（拷贝，不可变）。
func (m *MockRunner) Commands() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.commands))
	copy(out, m.commands)
	return out
}

// CommandCount 返回收到的命令数。
func (m *MockRunner) CommandCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.commands)
}

// Reset 清空记录和 responder（用于 t.Cleanup 或手动重置）。
func (m *MockRunner) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.commands = nil
	m.responders = nil
	m.closed = false
}

func containsSubstr(s, sub string) bool {
	if sub == "" {
		return false
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// MockConnProvider 是 SSHConnProvider 的测试替身。
// 用于 transport 测试——SFTP/docker 管道传输需要底层连接。
// GetClient 返回 nil（因为 SFTP 测试不会真实走网络），
// RunStream 记录命令并可选返回错误。
type MockConnProvider struct {
	mu        sync.Mutex
	commands  []string
	streamErr error
}

// NewMockConnProvider 创建 MockConnProvider。
func NewMockConnProvider() *MockConnProvider {
	return &MockConnProvider{}
}

// GetClient 返回 nil（SFTP 测试场景不会真实建通道）。
func (m *MockConnProvider) GetClient() *ssh.Client {
	return nil
}

// RunStream 实现 SSHConnProvider。
func (m *MockConnProvider) RunStream(cmd string, stdout, stderr io.Writer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.commands = append(m.commands, cmd)
	return m.streamErr
}

// SetStreamError 设置 RunStream 下次返回的错误。
func (m *MockConnProvider) SetStreamError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.streamErr = err
}

// Commands 返回收到的命令列表。
func (m *MockConnProvider) Commands() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.commands))
	copy(out, m.commands)
	return out
}

// 用于 fmt.Stringer，方便调试。
func (m *MockRunner) String() string {
	return fmt.Sprintf("MockRunner{cmds: %d, closed: %v}", m.CommandCount(), m.Closed())
}
