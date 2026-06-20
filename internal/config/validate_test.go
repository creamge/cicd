package config

import (
	"os"
	"testing"
)

// --- Validate 分支覆盖测试 ---

func TestValidate_NoProjects(t *testing.T) {
	cfg := &Config{
		Servers:  map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for no projects")
	}
}

func TestValidate_MissingType(t *testing.T) {
	cfg := &Config{
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"web": {Server: "prod", GitHub: GitHubConfig{Token: "t"}},
		},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for missing type")
	}
}

func TestValidate_MissingToken(t *testing.T) {
	cfg := &Config{
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"web": {Type: "vue", Server: "prod"},
		},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for missing token")
	}
}

func TestValidate_ProjectLevelToken(t *testing.T) {
	cfg := &Config{
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"web": {Type: "vue", Server: "prod", GitHub: GitHubConfig{Token: "project-token"}},
		},
	}
	err := Validate(cfg)
	if err != nil {
		t.Fatalf("project-level token should suffice: %v", err)
	}
}

func TestValidate_MissingServerRef(t *testing.T) {
	cfg := &Config{
		GitHub:   GitHubConfig{Token: "t"},
		Servers:  map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{"web": {Type: "vue"}},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for missing server reference")
	}
}

func TestValidate_UnknownServerRef(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"web": {Type: "vue", Server: "staging"},
		},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for unknown server reference")
	}
}

func TestValidate_UnknownType(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"web": {Type: "rust", Server: "prod"},
		},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for unknown type")
	}
}

func TestValidate_JavaMissingMode(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"api": {Type: "java", Server: "prod"},
		},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for java without mode")
	}
}

func TestValidate_JavaInvalidMode(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"api": {Type: "java", Server: "prod", Deploy: DeployConfig{Mode: "invalid"}},
		},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for java with invalid mode")
	}
}

func TestValidate_JavaJar_Success(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"api": {Type: "java", Server: "prod", Deploy: DeployConfig{Mode: "jar"}},
		},
	}
	if err := Validate(cfg); err != nil {
		t.Fatalf("java+jar should pass: %v", err)
	}
}

func TestValidate_JavaDocker_Success(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"api": {
				Type:   "java",
				Server: "prod",
				Deploy: DeployConfig{Mode: "docker"},
				Build:  BuildConfig{Dockerfile: "Dockerfile", ImageName: "api:latest"},
			},
		},
	}
	if err := Validate(cfg); err != nil {
		t.Fatalf("java+docker should pass: %v", err)
	}
}

func TestValidate_JavaDocker_MissingDockerfile(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"api": {
				Type:   "java",
				Server: "prod",
				Deploy: DeployConfig{Mode: "docker"},
				Build:  BuildConfig{ImageName: "api:latest"},
			},
		},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for docker mode missing dockerfile")
	}
}

func TestValidate_JavaDocker_MissingImageName(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"api": {
				Type:   "java",
				Server: "prod",
				Deploy: DeployConfig{Mode: "docker"},
				Build:  BuildConfig{Dockerfile: "Dockerfile"},
			},
		},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for docker mode missing image_name")
	}
}

func TestValidate_PythonMissingMode(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"bot": {Type: "python", Server: "prod"},
		},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for python without mode")
	}
}

func TestValidate_PythonInvalidMode(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"bot": {Type: "python", Server: "prod", Deploy: DeployConfig{Mode: "invalid"}},
		},
	}
	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected error for python with invalid mode")
	}
}

func TestValidate_PythonDocker_Success(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"bot": {
				Type:   "python",
				Server: "prod",
				Deploy: DeployConfig{Mode: "docker"},
				Build:  BuildConfig{Dockerfile: "Dockerfile", ImageName: "bot:latest"},
			},
		},
	}
	if err := Validate(cfg); err != nil {
		t.Fatalf("python+docker should pass: %v", err)
	}
}

func TestValidate_PythonRaw_Success(t *testing.T) {
	cfg := &Config{
		GitHub:  GitHubConfig{Token: "t"},
		Servers: map[string]Server{"prod": {Host: "h"}},
		Projects: map[string]Project{
			"bot": {Type: "python", Server: "prod", Deploy: DeployConfig{Mode: "raw"}},
		},
	}
	if err := Validate(cfg); err != nil {
		t.Fatalf("python+raw should pass: %v", err)
	}
}

// --- Load 错误路径 ---

func TestLoad_NonexistentFile(t *testing.T) {
	_, err := Load("/nonexistent/path/deploy.yaml")
	if err == nil {
		t.Fatal("expected error for nonexistent config file")
	}
}

func TestLoad_InvalidYAML(t *testing.T) {
	tmpFile := writeTemp(t, "invalid: yaml: [broken")
	_, err := Load(tmpFile)
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

// 需要重新定义 writeTemp（在 config_test.go 中已定义，Go 不允许重复）
// 所以直接用 t.TempDir
func writeTempValidate(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "deploy-test-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(content)
	f.Close()
	return f.Name()
}

func TestLoad_YAMLParseError(t *testing.T) {
	tmpFile := writeTempValidate(t, ":\n  - invalid: [")
	_, err := Load(tmpFile)
	if err == nil {
		t.Fatal("expected YAML parse error")
	}
}
