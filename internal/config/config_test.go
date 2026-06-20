package config

import (
	"os"
	"testing"
)

func TestLoad_ValidConfig(t *testing.T) {
	// 设置环境变量
	os.Setenv("GITHUB_TOKEN", "ghp_testtoken123")
	os.Setenv("PROD_SSH_PWD", "secret123")
	defer os.Unsetenv("GITHUB_TOKEN")
	defer os.Unsetenv("PROD_SSH_PWD")

	yamlContent := `
github:
  token: "${GITHUB_TOKEN}"
  default_branch: "main"
servers:
  prod:
    host: "192.168.1.100"
    port: 22
    user: "deploy"
    password: "${PROD_SSH_PWD}"
    work_dir: "/opt/apps"
projects:
  web:
    type: "vue"
    github:
      repo: "my-org/web"
      branch: "main"
    build:
      command: "npm run build"
      artifact_dir: "dist"
    server: "prod"
    deploy:
      target_dir: "/usr/share/nginx/html/web"
      nginx_reload: true
`
	tmpFile := writeTemp(t, yamlContent)
	cfg, err := Load(tmpFile)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.GitHub.Token != "ghp_testtoken123" {
		t.Errorf("token not expanded: got %s", cfg.GitHub.Token)
	}
	if cfg.Servers["prod"].Password != "secret123" {
		t.Errorf("password not expanded: got %s", cfg.Servers["prod"].Password)
	}
	if cfg.Projects["web"].Type != "vue" {
		t.Errorf("project type wrong: got %s", cfg.Projects["web"].Type)
	}
}

func TestLoad_UnsetEnvVar_Fatal(t *testing.T) {
	os.Unsetenv("NONEXISTENT_VAR_XYZ")
	yamlContent := `
github:
  token: "${NONEXISTENT_VAR_XYZ}"
servers: {}
projects: {}
`
	tmpFile := writeTemp(t, yamlContent)
	_, err := Load(tmpFile)
	if err == nil {
		t.Fatal("expected error for unset env var, got nil")
	}
}

// Task 4 边界测试

func TestExpandEnv_MultipleVars(t *testing.T) {
	os.Setenv("VAR_A", "alpha")
	os.Setenv("VAR_B", "beta")
	defer os.Unsetenv("VAR_A")
	defer os.Unsetenv("VAR_B")

	result, err := expandEnv("${VAR_A}/${VAR_B}/literal")
	if err != nil {
		t.Fatal(err)
	}
	if result != "alpha/beta/literal" {
		t.Errorf("got %s", result)
	}
}

func TestExpandEnv_NoVars(t *testing.T) {
	result, err := expandEnv("plain string no vars")
	if err != nil {
		t.Fatal(err)
	}
	if result != "plain string no vars" {
		t.Errorf("got %s", result)
	}
}

func TestExpandEnv_PartialUnset(t *testing.T) {
	os.Setenv("VAR_SET", "ok")
	os.Unsetenv("VAR_UNSET_XYZ")
	defer os.Unsetenv("VAR_SET")

	_, err := expandEnv("${VAR_SET}/${VAR_UNSET_XYZ}")
	if err == nil {
		t.Fatal("expected error for partially unset vars")
	}
}

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp("", "deploy-test-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(content)
	f.Close()
	return f.Name()
}
