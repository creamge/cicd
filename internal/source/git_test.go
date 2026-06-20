package source

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeRepo(t *testing.T) {
	got := sanitizeRepo("my-org/my-repo")
	if got != "github.com/my-org/my-repo" {
		t.Errorf("got %s", got)
	}
}

func TestCacheDir(t *testing.T) {
	dir, err := cacheDir("test-project")
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	expected := filepath.Join(home, ".deploy-cache", "test-project")
	// Windows 路径可能用反斜杠，统一比较
	if filepath.ToSlash(dir) != filepath.ToSlash(expected) {
		t.Errorf("got %s, expected %s", dir, expected)
	}
	// 确保路径含 .deploy-cache
	if !strings.Contains(filepath.ToSlash(dir), ".deploy-cache/test-project") {
		t.Errorf("cache dir %s does not contain expected segment", dir)
	}
}
