package remote

import (
	"strings"
	"testing"
)

// containsSubstr 测试（MockRunner 内部用的辅助函数）
func TestContainsSubstr(t *testing.T) {
	tests := []struct {
		s, sub string
		want   bool
	}{
		{"docker run -d", "docker run", true},
		{"docker run -d", "docker stop", false},
		{"hello world", "world", true},
		{"hello", "world", false},
		{"abc", "", false}, // 空 sub 永远 false
		{"", "x", false},
		{"xxx", "x", true},
	}
	for _, tt := range tests {
		got := containsSubstr(tt.s, tt.sub)
		if got != tt.want {
			t.Errorf("containsSubstr(%q, %q) = %v, want %v", tt.s, tt.sub, got, tt.want)
		}
	}
}

// MockRunner 行为测试
func TestMockRunner_RecordsCommands(t *testing.T) {
	m := &MockRunner{}
	m.Run("docker stop x")
	m.Run("docker run y")
	m.RunDetached("java -jar app", "/tmp/log")

	cmds := m.Commands()
	wantCount := 3
	if len(cmds) != wantCount {
		t.Fatalf("expected %d commands, got %d: %v", wantCount, len(cmds), cmds)
	}
	if cmds[0] != "docker stop x" {
		t.Errorf("cmd[0] = %q", cmds[0])
	}
	if !strings.HasPrefix(cmds[2], "DETACHED:") {
		t.Errorf("detached cmd should have prefix, got: %q", cmds[2])
	}
}

func TestMockRunner_ResponseMatching(t *testing.T) {
	m := &MockRunner{}
	m.SetResponse("docker inspect", "sha256:abc")
	m.SetError("docker run", errStub("port conflict"))

	// 命中 response
	out, err := m.Run("docker inspect img")
	if err != nil {
		t.Errorf("expected nil err, got %v", err)
	}
	if out != "sha256:abc" {
		t.Errorf("expected response output, got %q", out)
	}

	// 命中 error
	_, err = m.Run("docker run -d img")
	if err == nil || !strings.Contains(err.Error(), "port conflict") {
		t.Errorf("expected port conflict err, got %v", err)
	}

	// 未命中：默认 ("", nil)
	out, err = m.Run("unknown cmd")
	if err != nil || out != "" {
		t.Errorf("unmatched should return empty+nil, got %q %v", out, err)
	}
}

func TestMockRunner_Close(t *testing.T) {
	m := &MockRunner{}
	if m.Closed() {
		t.Error("should not be closed initially")
	}
	m.Close()
	if !m.Closed() {
		t.Error("should be closed after Close()")
	}
}

func TestMockRunner_Reset(t *testing.T) {
	m := &MockRunner{}
	m.Run("cmd1")
	m.SetResponse("x", "y")
	m.Reset()
	if m.CommandCount() != 0 {
		t.Error("Reset should clear commands")
	}
	if m.Closed() {
		t.Error("Reset should clear closed state")
	}
}

// errStub 简单错误类型
type errStub string

func (e errStub) Error() string { return string(e) }
