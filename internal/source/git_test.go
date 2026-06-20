package source

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cicd/internal/config"
)

func TestSanitizeRepo(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"my-org/my-repo", "github.com/my-org/my-repo"},
		{"a/b/c", "github.com/a/b/c"},
		{"", "github.com/"},
	}
	for _, tt := range tests {
		got := sanitizeRepo(tt.input)
		if got != tt.want {
			t.Errorf("sanitizeRepo(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestCacheDir(t *testing.T) {
	dir, err := cacheDir("test-project")
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	expected := filepath.Join(home, ".deploy-cache", "test-project")
	if filepath.ToSlash(dir) != filepath.ToSlash(expected) {
		t.Errorf("got %s, expected %s", dir, expected)
	}
	if !strings.Contains(filepath.ToSlash(dir), ".deploy-cache/test-project") {
		t.Errorf("cache dir %s does not contain expected segment", dir)
	}
}

// TestPull_GoGit_NonexistentRepo 测试 go-git clone 失败路径：
// 不存在的仓库应返回错误，且错误信息包含脱敏的仓库地址
func TestPull_GoGit_NonexistentRepo(t *testing.T) {
	cacheBase := t.TempDir()
	t.Setenv("HOME", cacheBase)
	t.Setenv("USERPROFILE", cacheBase)

	cfg := config.GitHubConfig{
		Token:        "fake-token",
		UseSystemGit: false,
	}

	_, _, err := Pull("gogit-fail-test", cfg, "definitely-nonexistent-org-xyz/repo", "main")
	if err == nil {
		t.Fatal("expected error for clone of nonexistent repo")
	}
	// 错误信息应包含脱敏的仓库地址（不带 token）
	if !strings.Contains(err.Error(), "github.com/definitely-nonexistent-org-xyz/repo") {
		t.Errorf("error should contain sanitized repo name: %v", err)
	}
}
