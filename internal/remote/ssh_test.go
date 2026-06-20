package remote

import (
	"os"
	"strings"
	"testing"

	"cicd/internal/config"
)

func TestExpandHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"tilde", "~/.ssh/id_rsa", home + "/.ssh/id_rsa"},
		{"absolute", "/absolute/path", "/absolute/path"},
		{"empty", "", ""},
		{"relative", "relative/path", "relative/path"},
		{"tilde_only", "~", home},
		{"tilde_slash", "~/", home + "/"},
		{"no_tilde_relative", "foo/bar", "foo/bar"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := expandHome(tt.input)
			if filepathSlash(got) != filepathSlash(tt.want) {
				t.Errorf("expandHome(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// filepathSlash 统一路径分隔符比较（Windows 兼容）
func filepathSlash(s string) string {
	return strings.ReplaceAll(s, "\\", "/")
}

func TestShellSingleQuote(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"simple", "simple", "'simple'"},
		{"empty", "", "''"},
		{"single_quote", "it's", "'it'\\''s'"},
		{"multiple_quotes", "a'b'c", "'a'\\''b'\\''c'"},
		{"no_special", "hello world", "'hello world'"},
		{"dollar", "$HOME", "'$HOME'"},
		{"backtick", "`cmd`", "'`cmd`'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shellSingleQuote(tt.input)
			if got != tt.want {
				t.Errorf("shellSingleQuote(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// TestNewClient_NoAuth 测试没有认证方式时的错误
func TestNewClient_NoAuth(t *testing.T) {
	srv := config.Server{Host: "localhost", Port: 22, User: "deploy"}
	_, err := NewClient(srv)
	if err == nil {
		t.Fatal("expected error when no auth method provided")
	}
	if !strings.Contains(err.Error(), "no authentication method") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestNewClient_InvalidKeyPath 测试 SSH key 路径不存在时的错误
func TestNewClient_InvalidKeyPath(t *testing.T) {
	srv := config.Server{
		Host:   "localhost",
		Port:   22,
		User:   "deploy",
		SSHKey: "/nonexistent/key/path",
	}
	_, err := NewClient(srv)
	if err == nil {
		t.Fatal("expected error for nonexistent ssh key")
	}
	if !strings.Contains(err.Error(), "read ssh key") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestNewClient_ConnectionFailure 测试连接不存在的服务器时的错误
func TestNewClient_ConnectionFailure(t *testing.T) {
	srv := config.Server{
		Host:     "127.0.0.1",
		Port:     1, // 不会被占用的端口
		User:     "deploy",
		Password: "test",
	}
	_, err := NewClient(srv)
	if err == nil {
		t.Fatal("expected connection error")
	}
	if !strings.Contains(err.Error(), "ssh dial") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestNewClient_DefaultPort 测试 port=0 时使用默认端口 22
// （通过观察错误消息中的端口来验证）
func TestNewClient_DefaultPort(t *testing.T) {
	srv := config.Server{
		Host:     "127.0.0.1",
		Port:     0, // 应默认为 22
		User:     "deploy",
		Password: "test",
	}
	_, err := NewClient(srv)
	if err == nil {
		t.Fatal("expected connection error")
	}
	// 错误消息应包含 :22
	if !strings.Contains(err.Error(), "127.0.0.1:22") {
		t.Errorf("error should contain default port 22: %v", err)
	}
}
