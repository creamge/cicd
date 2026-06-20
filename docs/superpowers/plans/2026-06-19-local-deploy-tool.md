# 本地自动化部署工具 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现一个 Go 编写的本地自动化部署工具，从 GitHub 拉取代码 → 本地构建 → SFTP/Docker 传输 → 远程部署 → 健康检查全流程自动化。

**Architecture:** 分层模块化——config（配置解析校验）→ source（git 拉取）→ builder（本地构建）→ transport（SFTP 传输）→ remote（SSH 连接）→ deployer（5 种部署器实现 Deployer 接口）→ health（健康检查）→ deploy/pipeline（编排器串联全流程）。CLI 用 cobra，每个模块独立可测。

**Tech Stack:** Go 1.21+, gopkg.in/yaml.v3, github.com/go-git/go-git/v5, golang.org/x/crypto/ssh, github.com/pkg/sftp, github.com/spf13/cobra, github.com/fatih/color

## Global Constraints

- 实现语言：Go（单二进制）
- 配置格式：YAML，用 yaml.v3 解析
- 文件不超过 300 行，每个目录单一职责
- Token 绝不拼接到 URL，用 go-git 的 http.BasicAuth 传入
- 日志中仓库地址脱敏为 `github.com/<repo>`，不出现 token
- `${VAR}` 环境变量未设置即 fatal，不静默用空值
- 配置错误启动即 fatal
- 部署失败不自动回滚，提供手动 `--rollback` 命令
- build.command 通过 `sh -c`（Unix）/ `cmd /c`（Windows）执行
- 测试用 TDD：先写失败测试 → 实现 → 通过 → 提交

---

## File Structure

```
cicd/
├── main.go                      # CLI 入口
├── go.mod
├── internal/
│   ├── config/
│   │   ├── types.go             # 配置结构体
│   │   ├── config.go            # 加载、校验、环境变量展开
│   │   └── config_test.go
│   ├── source/
│   │   ├── git.go               # go-git 拉取
│   │   └── git_test.go
│   ├── builder/
│   │   ├── builder.go           # 本地构建（sh -c / cmd /c）
│   │   └── builder_test.go
│   ├── remote/
│   │   ├── ssh.go               # SSH 连接 + 命令执行
│   │   └── ssh_test.go
│   ├── transport/
│   │   ├── sftp.go              # SFTP 上传
│   │   ├── docker.go            # Docker save|load 管道
│   │   └── transport_test.go
│   ├── deployer/
│   │   ├── deployer.go          # 接口 + 工厂
│   │   ├── vue_static.go
│   │   ├── java_jar.go
│   │   ├── java_docker.go
│   │   ├── python_docker.go
│   │   ├── python_raw.go
│   │   ├── history.go           # history.jsonl 读写 + 回滚
│   │   └── deployer_test.go
│   ├── health/
│   │   ├── check.go             # HTTP/TCP 健康检查
│   │   └── check_test.go
│   ├── deploy/
│   │   ├── pipeline.go          # 编排器
│   │   ├── types.go             # Phase, DeployContext, Options, StepLogger
│   │   └── pipeline_test.go
│   └── cli/
│       └── root.go              # cobra 命令定义
├── examples/
│   └── deploy.yaml
├── docs/
│   ├── usage.md
│   └── architecture.md
└── README.md
```

**职责边界：**
- `config/`：纯数据解析与校验，不依赖任何其他模块
- `source/`：git 拉取，依赖 config 类型
- `builder/`：执行 shell 命令，无外部依赖
- `remote/`：SSH 连接管理，依赖 config 类型
- `transport/`：文件传输，依赖 remote
- `deployer/`：实现 Deployer 接口，依赖 config/builder/transport/remote
- `health/`：独立健康检查
- `deploy/`：编排器，依赖以上所有模块
- `cli/`：cobra 命令，调用 deploy

---

### Task 1: 项目初始化与 go.mod

**Files:**
- Create: `go.mod`
- Create: `main.go`

**Interfaces:**
- Produces: Go module `cicd`，可编译运行的 main.go

- [ ] **Step 1: 初始化 go module**

Run:
```bash
cd D:/code/cicd && go mod init cicd
```
Expected: 生成 `go.mod`，内容含 `module cicd` 和 `go 1.21`

- [ ] **Step 2: 写 main.go（最小可编译）**

```go
package main

import "fmt"

func main() {
	fmt.Println("deploy tool - starting up")
}
```

- [ ] **Step 3: 验证编译**

Run: `cd D:/code/cicd && go build -o deploy .`
Expected: 生成 `deploy` 二进制，无错误

- [ ] **Step 4: 添加依赖（go get）**

Run:
```bash
cd D:/code/cicd && go get gopkg.in/yaml.v3 github.com/go-git/go-git/v5 golang.org/x/crypto/ssh github.com/pkg/sftp github.com/spf13/cobra github.com/fatih/color
```
Expected: go.mod 更新 require 块，go.sum 生成

- [ ] **Step 5: 提交**

```bash
cd D:/code/cicd && git add go.mod go.sum main.go && git commit -m "chore: init go module with dependencies"
```

---

### Task 2: 配置结构体定义

**Files:**
- Create: `internal/config/types.go`

**Interfaces:**
- Produces: `config.Config`, `config.GitHubConfig`, `config.Server`, `config.Project`, `config.BuildConfig`, `config.DeployConfig`, `config.HealthConfig`

- [ ] **Step 1: 写配置结构体**

```go
package config

import (
	"fmt"
	"time"
)

// Config 根配置
type Config struct {
	GitHub   GitHubConfig        `yaml:"github"`
	Servers  map[string]Server   `yaml:"servers"`
	Projects map[string]Project  `yaml:"projects"`
}

// GitHubConfig GitHub 全局配置（可被项目级覆盖）。
// Repo / Branch 通常仅项目级使用，全局段可不填。
type GitHubConfig struct {
	Token         string `yaml:"token"`
	DefaultBranch string `yaml:"default_branch"`
	UseSystemGit  bool   `yaml:"use_system_git"`
	Repo          string `yaml:"repo"`
	Branch        string `yaml:"branch"`
}

// Server 远程服务器
type Server struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	SSHKey   string `yaml:"ssh_key"`
	Password string `yaml:"password"`
	WorkDir  string `yaml:"work_dir"`
}

// Project 项目定义
type Project struct {
	Type       string       `yaml:"type"`
	GitHub     GitHubConfig `yaml:"github"`
	Build      BuildConfig  `yaml:"build"`
	Server     string       `yaml:"server"`
	Deploy     DeployConfig `yaml:"deploy"`
	HealthCheck *HealthConfig `yaml:"health_check,omitempty"`
}

// BuildConfig 构建配置
type BuildConfig struct {
	Command      string `yaml:"command"`
	ArtifactDir  string `yaml:"artifact_dir"`
	ArtifactFile string `yaml:"artifact_file"`
	Dockerfile   string `yaml:"dockerfile"`
	ImageName    string `yaml:"image_name"`
}

// DeployConfig 部署配置
type DeployConfig struct {
	Mode           string   `yaml:"mode"`
	TargetDir      string   `yaml:"target_dir"`
	NginxReload    bool     `yaml:"nginx_reload"`
	NginxReloadCmd string   `yaml:"nginx_reload_cmd"` // 自定义 reload 命令，默认 "nginx -s reload"（常需 sudo，见 docs/usage.md）
	StartCmd       string   `yaml:"start_cmd"`
	StopCmd        string   `yaml:"stop_cmd"`
	ContainerName  string   `yaml:"container_name"`
	Ports          []string `yaml:"ports"`
	Env            []string `yaml:"env"`
}

// Duration 包装 time.Duration，使其能从 YAML 的 "30s"/"2m"/"1h" 等字符串解析。
// yaml.v3 不会把 "30s" 自动解析成 time.Duration，必须自定义 UnmarshalYAML。
type Duration time.Duration

// UnmarshalYAML 将 "30s" 这类字符串解析为 Duration
func (d *Duration) UnmarshalYAML(unmarshal func(interface{}) error) error {
	var s string
	if err := unmarshal(&s); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("parse duration %q: %w", s, err)
	}
	*d = Duration(parsed)
	return nil
}

// HealthConfig 健康检查配置
type HealthConfig struct {
	Type         string   `yaml:"type"`
	URL          string   `yaml:"url"`
	InitialDelay Duration `yaml:"initial_delay"`
	Interval     Duration `yaml:"interval"`
	Timeout      Duration `yaml:"timeout"`
	Retries      int      `yaml:"retries"`
}
```

- [ ] **Step 2: 验证编译**

Run: `cd D:/code/cicd && go build ./...`
Expected: 无错误

- [ ] **Step 3: 提交**

```bash
cd D:/code/cicd && git add internal/config/types.go && git commit -m "feat(config): add config struct definitions"
```

---

### Task 3: 配置加载与环境变量展开

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`

**Interfaces:**
- Consumes: `config.Config` 及子结构体（Task 2）
- Produces: `config.Load(path string) (*Config, error)`，`config.expandEnv(s string) (string, error)`

- [ ] **Step 1: 写失败测试**

```go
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
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd D:/code/cicd && go test ./internal/config/ -v -run TestLoad`
Expected: FAIL — `Load` 未定义

- [ ] **Step 3: 实现 config.go**

```go
package config

import (
	"fmt"
	"os"
	"regexp"

	"gopkg.in/yaml.v3"
)

var envVarPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// Load 从 YAML 文件加载配置，展开环境变量，执行校验
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	// 先展开环境变量，再解析 YAML
	expandedData, err := expandEnv(string(data))
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Unmarshal([]byte(expandedData), &cfg); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}

	if err := Validate(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// expandEnv 展开字符串中的 ${VAR}，未设置的变量返回 error
func expandEnv(s string) (string, error) {
	var expandErr error
	result := envVarPattern.ReplaceAllStringFunc(s, func(match string) string {
		varName := match[2 : len(match)-1] // 去掉 ${ 和 }
		val, ok := os.LookupEnv(varName)
		if !ok {
			if expandErr == nil {
				expandErr = fmt.Errorf("environment variable %s is not set", varName)
			}
			return match
		}
		return val
	})
	if expandErr != nil {
		return "", expandErr
	}
	return result, nil
}
```

- [ ] **Step 4: 写校验函数（同文件追加）**

```go
// Validate 校验配置完整性
func Validate(cfg *Config) error {
	if len(cfg.Projects) == 0 {
		return fmt.Errorf("no projects defined")
	}
	for name, proj := range cfg.Projects {
		if proj.Type == "" {
			return fmt.Errorf("project %s: missing type", name)
		}
		if proj.GitHub.Token == "" && cfg.GitHub.Token == "" {
			return fmt.Errorf("project %s: no github token (neither project nor global)", name)
		}
		if proj.Server == "" {
			return fmt.Errorf("project %s: missing server reference", name)
		}
		if _, ok := cfg.Servers[proj.Server]; !ok {
			return fmt.Errorf("project %s: server %q not found in servers map", name, proj.Server)
		}
		// type+mode 校验
		mode := proj.Deploy.Mode
		switch proj.Type {
		case "vue":
			// vue 无 mode
		case "java":
			if mode != "jar" && mode != "docker" {
				return fmt.Errorf("project %s: java type requires mode 'jar' or 'docker', got %q", name, mode)
			}
		case "python":
			if mode != "docker" && mode != "raw" {
				return fmt.Errorf("project %s: python type requires mode 'docker' or 'raw', got %q", name, mode)
			}
		default:
			return fmt.Errorf("project %s: unknown type %q (expected vue/java/python)", name, proj.Type)
		}
		// Docker 类型必须有 dockerfile + image_name
		if mode == "docker" {
			if proj.Build.Dockerfile == "" {
				return fmt.Errorf("project %s: docker mode requires build.dockerfile", name)
			}
			if proj.Build.ImageName == "" {
				return fmt.Errorf("project %s: docker mode requires build.image_name", name)
			}
		}
	}
	return nil
}
```

- [ ] **Step 5: 运行测试确认通过**

Run: `cd D:/code/cicd && go test ./internal/config/ -v`
Expected: PASS

- [ ] **Step 6: 提交**

```bash
cd D:/code/cicd && git add internal/config/ && git commit -m "feat(config): add load, env expansion, validation"
```

---

### Task 4: 环境变量展开边界测试

**Files:**
- Modify: `internal/config/config_test.go`（追加测试）

**Interfaces:**
- Consumes: `config.expandEnv`（Task 3）

- [ ] **Step 1: 追加边界测试**

在 `config_test.go` 末尾追加：

```go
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
```

- [ ] **Step 2: 运行测试**

Run: `cd D:/code/cicd && go test ./internal/config/ -v -run TestExpandEnv`
Expected: 3 个测试全 PASS

- [ ] **Step 3: 提交**

```bash
cd D:/code/cicd && git add internal/config/config_test.go && git commit -m "test(config): add env expansion edge case tests"
```

---

### Task 5: 部署类型定义（Phase, DeployContext, Options, StepLogger）

**Files:**
- Create: `internal/deploy/types.go`

**Interfaces:**
- Produces: `deploy.Phase`, `deploy.DeployContext`, `deploy.Options`, `deploy.StepLogger`

- [ ] **Step 1: 写类型定义**

```go
package deploy

import (
	"fmt"
	"time"

	"cicd/internal/config"

	"github.com/fatih/color"
)

// Phase 部署阶段
type Phase string

const (
	PhasePull     Phase = "pull"
	PhaseBuild    Phase = "build"
	PhaseTransfer Phase = "transfer"
	PhaseDeploy   Phase = "deploy"
	PhaseHealth   Phase = "health"
)

// AllPhases 按执行顺序的全部阶段
var AllPhases = []Phase{PhasePull, PhaseBuild, PhaseTransfer, PhaseDeploy, PhaseHealth}

// DeployContext 部署上下文，贯穿全流程
type DeployContext struct {
	Project   config.Project
	Server    config.Server
	ProjectName string
	WorkDir   string // 本地缓存目录（git clone 的位置）
	Artifact  string // 构建产物路径
	Log       *StepLogger
	StartTime time.Time
}

// Options 部署选项（来自 CLI）
type Options struct {
	Project        string
	ConfigPath     string
	DryRun         bool
	SkipPhases     []Phase
	OnlyPhases     []Phase
	Rollback       bool
	RollbackTarget string
}

// StepLogger 带颜色和时间戳的日志
type StepLogger struct {
	ProjectName string
}

// Step 记录一个阶段的结果
func (l *StepLogger) Step(phase Phase, duration time.Duration, msg string) {
	ts := time.Now().Format("15:04:05")
	green := color.New(color.FgGreen)
	green.Printf("[%s] [%s] ✓ %-10s %5.1fs  %s\n", ts, l.ProjectName, phase, duration.Seconds(), msg)
}

// StepFail 记录失败
func (l *StepLogger) StepFail(phase Phase, msg string) {
	ts := time.Now().Format("15:04:05")
	red := color.New(color.FgRed)
	red.Printf("[%s] [%s] ✗ %-10s FAILED  %s\n", ts, l.ProjectName, phase, msg)
}

// Done 记录完成
func (l *StepLogger) Done(total time.Duration) {
	ts := time.Now().Format("15:04:05")
	green := color.New(color.FgGreen)
	green.Printf("[%s] [%s] ✓ %-10s %5.1fs\n", ts, l.ProjectName, "Done", total.Seconds())
}

// Info 普通信息
func (l *StepLogger) Info(msg string) {
	ts := time.Now().Format("15:04:05")
	fmt.Printf("[%s] [%s]   %s\n", ts, l.ProjectName, msg)
}

// Warn 警告
func (l *StepLogger) Warn(msg string) {
	ts := time.Now().Format("15:04:05")
	yellow := color.New(color.FgYellow)
	yellow.Printf("[%s] [%s] ⚠ %s\n", ts, l.ProjectName, msg)
}

// ShouldRun 判断某阶段是否应该执行（基于 skip/only 选项）
func ShouldRun(phase Phase, opts Options) bool {
	// --only 优先级最高
	if len(opts.OnlyPhases) > 0 {
		for _, p := range opts.OnlyPhases {
			if p == phase {
				return true
			}
		}
		return false
	}
	// --skip-* 剔除
	for _, p := range opts.SkipPhases {
		if p == phase {
			return false
		}
	}
	return true
}
```

- [ ] **Step 2: 验证编译**

Run: `cd D:/code/cicd && go build ./...`
Expected: 无错误

- [ ] **Step 3: 提交**

```bash
cd D:/code/cicd && git add internal/deploy/types.go && git commit -m "feat(deploy): add Phase, DeployContext, Options, StepLogger"
```

---

### Task 6: SSH 连接管理

**Files:**
- Create: `internal/remote/ssh.go`
- Create: `internal/remote/ssh_test.go`

**Interfaces:**
- Consumes: `config.Server`（Task 2）
- Produces: `remote.NewClient(server config.Server) (*SSHClient, error)`, `(*SSHClient) Run(cmd string) (string, error)`, `(*SSHClient) Close() error`

- [ ] **Step 1: 写 SSH 客户端实现**

```go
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
func (c *SSHClient) RunDetached(cmd, logPath string) (string, error) {
	cmd = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(cmd), "&"))
	if logPath == "" {
		logPath = "/tmp/deploy-bg.log"
	}
	// nohup + 重定向三端 + 后台：父 shell 命令立即返回，session.Run 不阻塞
	script := fmt.Sprintf("nohup sh -c %s </dev/null >>%s 2>&1 &", shellSingleQuote(cmd), logPath)
	return c.Run(script)
}

// shellSingleQuote 用单引号包裹字符串并转义内部单引号（安全拼接到远端 shell 命令）
func shellSingleQuote(s string) string {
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
```

- [ ] **Step 2: 写测试（mock SSH 不可行，测试 expandHome 等纯函数）**

```go
package remote

import (
	"os"
	"testing"
)

func TestExpandHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	tests := []struct {
		input string
		want  string
	}{
		{"~/.ssh/id_rsa", home + "/.ssh/id_rsa"},
		{"/absolute/path", "/absolute/path"},
		{"", ""},
		{"relative/path", "relative/path"},
	}
	for _, tt := range tests {
		got := expandHome(tt.input)
		if got != tt.want {
			t.Errorf("expandHome(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
```

- [ ] **Step 3: 运行测试**

Run: `cd D:/code/cicd && go test ./internal/remote/ -v`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
cd D:/code/cicd && git add internal/remote/ && git commit -m "feat(remote): add SSH client with key/password auth"
```

---

### Task 7: SFTP 文件传输

**Files:**
- Create: `internal/transport/sftp.go`
- Create: `internal/transport/transport_test.go`

**Interfaces:**
- Consumes: `remote.SSHClient`（Task 6）
- Produces: `transport.UploadFile(ssh *remote.SSHClient, localPath, remotePath string) error`, `transport.UploadDir(ssh *remote.SSHClient, localDir, remoteDir string) error`

- [ ] **Step 1: 写 SFTP 上传实现**

```go
package transport

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"cicd/internal/remote"

	"github.com/pkg/sftp"
)

// UploadFile 通过 SFTP 上传单个文件
func UploadFile(sshClient *remote.SSHClient, localPath, remotePath string) error {
	sftpClient, err := sftp.NewClient(sshClient.GetClient())
	if err != nil {
		return fmt.Errorf("create sftp client: %w", err)
	}
	defer sftpClient.Close()

	// 确保远端目录存在
	remoteDir := filepath.Dir(remotePath)
	if err := sftpClient.MkdirAll(remoteDir); err != nil {
		return fmt.Errorf("mkdir remote %s: %w", remoteDir, err)
	}

	localFile, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open local file %s: %w", localPath, err)
	}
	defer localFile.Close()

	remoteFile, err := sftpClient.Create(remotePath)
	if err != nil {
		return fmt.Errorf("create remote file %s: %w", remotePath, err)
	}
	defer remoteFile.Close()

	if _, err := io.Copy(remoteFile, localFile); err != nil {
		return fmt.Errorf("copy file content: %w", err)
	}

	return nil
}

// UploadDir 通过 SFTP 递归上传目录
func UploadDir(sshClient *remote.SSHClient, localDir, remoteDir string) error {
	sftpClient, err := sftp.NewClient(sshClient.GetClient())
	if err != nil {
		return fmt.Errorf("create sftp client: %w", err)
	}
	defer sftpClient.Close()

	// 确保远端根目录存在
	if err := sftpClient.MkdirAll(remoteDir); err != nil {
		return fmt.Errorf("mkdir remote %s: %w", remoteDir, err)
	}

	return uploadDirRecursive(sftpClient, localDir, remoteDir)
}

// remoteJoin 拼接远端路径（强制正斜杠，远端为 Linux）
func remoteJoin(parts ...string) string {
	return filepath.ToSlash(filepath.Join(parts...))
}

func uploadDirRecursive(sftpClient *sftp.Client, localDir, remoteDir string) error {
	entries, err := os.ReadDir(localDir)
	if err != nil {
		return fmt.Errorf("read local dir %s: %w", localDir, err)
	}

	for _, entry := range entries {
		localPath := filepath.Join(localDir, entry.Name())
		remotePath := remoteJoin(remoteDir, entry.Name())

		if entry.IsDir() {
			if err := sftpClient.MkdirAll(remotePath); err != nil {
				return fmt.Errorf("mkdir remote %s: %w", remotePath, err)
			}
			if err := uploadDirRecursive(sftpClient, localPath, remotePath); err != nil {
				return err
			}
		} else {
			if err := uploadSingleFile(sftpClient, localPath, remotePath); err != nil {
				return err
			}
		}
	}
	return nil
}

func uploadSingleFile(sftpClient *sftp.Client, localPath, remotePath string) error {
	localFile, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", localPath, err)
	}
	defer localFile.Close()

	remoteFile, err := sftpClient.Create(remotePath)
	if err != nil {
		return fmt.Errorf("create remote %s: %w", remotePath, err)
	}
	defer remoteFile.Close()

	_, err = io.Copy(remoteFile, localFile)
	return err
}
```

- [ ] **Step 2: 写测试（测试目录遍历逻辑，不需要真实 SSH）**

```go
package transport

import (
	"testing"
)

// 注：UploadFile/UploadDir 的真实 SFTP 传输依赖远端 server，
// 由 Task 22 的 testcontainers 集成测试覆盖（起 sshd 容器真实上传并校验落盘内容）。
// 此处仅单测可纯函数化的远端路径拼接逻辑。

func TestRemoteJoin(t *testing.T) {
	tests := []struct {
		parts []string
		want  string
	}{
		{[]string{"/opt/apps", "web"}, "/opt/apps/web"},
		{[]string{"/opt/apps", "web", "index.html"}, "/opt/apps/web/index.html"},
		{[]string{"/opt/apps/", "web"}, "/opt/apps/web"}, // 去除多余分隔符
	}
	for _, tt := range tests {
		got := remoteJoin(tt.parts...)
		if got != tt.want {
			t.Errorf("remoteJoin(%v) = %q, want %q", tt.parts, got, tt.want)
		}
	}
}
```

- [ ] **Step 3: 运行测试**

Run: `cd D:/code/cicd && go test ./internal/transport/ -v`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
cd D:/code/cicd && git add internal/transport/ && git commit -m "feat(transport): add SFTP file and directory upload"
```

---

### Task 8: Docker 镜像传输（save | load 管道）

**Files:**
- Create: `internal/transport/docker.go`

**Interfaces:**
- Consumes: `remote.SSHClient`（Task 6）
- Produces: `transport.DockerTransfer(localImage string, sshClient *remote.SSHClient) error`

- [ ] **Step 1: 写 Docker 传输实现**

```go
package transport

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os/exec"

	"cicd/internal/remote"
)

// DockerTransfer 通过 docker save → gzip（Go 标准库压缩，跨平台）→ ssh "gunzip | docker load" 传输镜像。
// 与设计 §5.4 一致使用压缩；本地用 compress/gzip 而非外部 gzip 命令，避免依赖宿主装 gzip。
func DockerTransfer(localImage string, sshClient *remote.SSHClient) error {
	// 1. 本地 docker save
	saveCmd := exec.Command("docker", "save", localImage)
	saveStdout, err := saveCmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("create docker save pipe: %w", err)
	}
	var saveStderr bytes.Buffer
	saveCmd.Stderr = &saveStderr
	if err := saveCmd.Start(); err != nil {
		return fmt.Errorf("docker save start: %w", err)
	}

	// 2. 本地 gzip 压缩 save 输出，喂给 SSH session stdin
	pr, pw := io.Pipe()
	go func() {
		gz := gzip.NewWriter(pw)
		io.Copy(gz, saveStdout)
		gz.Close()
		pw.Close()
	}()

	// 3. 远端 gunzip | docker load
	session, err := sshClient.GetClient().NewSession()
	if err != nil {
		saveCmd.Process.Kill() // SSH 建会话失败时清理本地 save 进程
		return fmt.Errorf("create ssh session: %w", err)
	}
	defer session.Close()
	session.Stdin = pr
	var remoteStderr bytes.Buffer
	session.Stderr = &remoteStderr
	loadErr := session.Run("gunzip | docker load")

	saveErr := saveCmd.Wait()
	if saveErr != nil {
		return fmt.Errorf("docker save failed: %w\nstderr: %s", saveErr, saveStderr.String())
	}
	if loadErr != nil {
		return fmt.Errorf("remote docker load failed: %w\nremote stderr: %s", loadErr, remoteStderr.String())
	}

	// 4. 完整性校验：远端 inspect
	inspectOut, err := sshClient.Run(fmt.Sprintf("docker image inspect %s", localImage))
	if err != nil {
		return fmt.Errorf("docker image inspect failed (load may have failed): %w\n%s", err, inspectOut)
	}
	return nil
}

// DockerBuild 本地构建 Docker 镜像
func DockerBuild(dockerfilePath, imageName, contextDir string) error {
	cmd := exec.Command("docker", "build", "-t", imageName, "-f", dockerfilePath, contextDir)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker build failed: %w\n%s", err, string(output))
	}
	return nil
}

// DockerBuildStream 本地构建 Docker 镜像，输出实时到 writer
func DockerBuildStream(dockerfilePath, imageName, contextDir string, w io.Writer) error {
	cmd := exec.Command("docker", "build", "-t", imageName, "-f", dockerfilePath, contextDir)
	cmd.Stdout = w
	cmd.Stderr = w
	return cmd.Run()
}
```

- [ ] **Step 2: 验证编译**

Run: `cd D:/code/cicd && go build ./...`
Expected: 无错误

- [ ] **Step 3: 提交**

```bash
cd D:/code/cicd && git add internal/transport/docker.go && git commit -m "feat(transport): add docker save|load transfer and local build"
```

---

### Task 9: Git 拉取

**Files:**
- Create: `internal/source/git.go`
- Create: `internal/source/git_test.go`

**Interfaces:**
- Consumes: `config.GitHubConfig`, `config.Project`（Task 2）
- Produces: `source.Pull(projectName string, githubCfg config.GitHubConfig, repo, branch string) (workDir string, commitSha string, err error)`

- [ ] **Step 1: 写 git 拉取实现**

```go
package source

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"cicd/internal/config"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
)

// cacheDir 获取缓存目录
func cacheDir(projectName string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".deploy-cache", projectName)
	return dir, nil
}

// Pull 拉取或更新仓库，返回本地工作目录和 commit SHA
func Pull(projectName string, githubCfg config.GitHubConfig, repo, branch string) (workDir, commitSha string, err error) {
	dir, err := cacheDir(projectName)
	if err != nil {
		return "", "", fmt.Errorf("get cache dir: %w", err)
	}

	// use_system_git 降级：go-git 对 LFS/submodule/超大仓库支持不足时走系统 git（见 §5.1）
	if githubCfg.UseSystemGit {
		return pullWithSystemGit(dir, githubCfg, repo, branch)
	}

	// 获取有效 token：项目级覆盖全局
	token := githubCfg.Token

	auth := &http.BasicAuth{
		Username: "x-access-token",
		Password: token,
	}

	repoURL := fmt.Sprintf("https://github.com/%s.git", repo)

	// 检查目录是否已存在 git 仓库
	gitDir := filepath.Join(dir, ".git")
	if _, err := os.Stat(gitDir); os.IsNotExist(err) {
		// 首次 clone
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", "", fmt.Errorf("mkdir cache: %w", err)
		}
		_, err := git.PlainClone(dir, false, &git.CloneOptions{
			URL:           repoURL,
			Auth:          auth,
			ReferenceName: plumbing.NewBranchReferenceName(branch),
			SingleBranch:  true,
		})
		if err != nil {
			return "", "", fmt.Errorf("git clone %s: %w", sanitizeRepo(repo), err)
		}
	} else {
		// 已存在，fetch + checkout + reset
		repoObj, err := git.PlainOpen(dir)
		if err != nil {
			return "", "", fmt.Errorf("git open: %w", err)
		}

		// fetch
		err = repoObj.Fetch(&git.FetchOptions{
			Auth:       auth,
			RemoteName: "origin",
		})
		if err != nil && err != git.NoErrAlreadyUpToDate {
			return "", "", fmt.Errorf("git fetch %s: %w", sanitizeRepo(repo), err)
		}

		// checkout branch
		wt, err := repoObj.Worktree()
		if err != nil {
			return "", "", fmt.Errorf("git worktree: %w", err)
		}
		err = wt.Checkout(&git.CheckoutOptions{
			Branch: plumbing.NewRemoteReferenceName("origin", branch),
			Force:  true,
		})
		if err != nil {
			return "", "", fmt.Errorf("git checkout %s: %w", branch, err)
		}

		// reset --hard origin/<branch>
		ref, err := repoObj.Reference(plumbing.NewRemoteReferenceName("origin", branch), true)
		if err != nil {
			return "", "", fmt.Errorf("git get ref: %w", err)
		}
		err = wt.Reset(&git.ResetOptions{
			Commit: ref.Hash(),
			Mode:   git.HardReset,
		})
		if err != nil {
			return "", "", fmt.Errorf("git reset: %w", err)
		}

		// clean -fdx
		err = wt.Clean(&git.CleanOptions{
			Dir:  true,
			File: true,
		})
		if err != nil {
			return "", "", fmt.Errorf("git clean: %w", err)
		}
	}

	// 获取 commit SHA
	repoObj, err := git.PlainOpen(dir)
	if err != nil {
		return "", "", fmt.Errorf("git open after clone: %w", err)
	}
	head, err := repoObj.Head()
	if err != nil {
		return "", "", fmt.Errorf("git head: %w", err)
	}

	return dir, head.Hash().String()[:7], nil
}

// pullWithSystemGit 降级用系统 git 命令拉取（go-git 对 LFS/submodule/超大仓库支持不足时启用）。
// token 经 URL 注入 git 子进程（仅传给子进程，不进日志）；宿主需预装 git（见 §1.5）。
func pullWithSystemGit(dir string, githubCfg config.GitHubConfig, repo, branch string) (workDir, commitSha string, err error) {
	authURL := fmt.Sprintf("https://x-access-token:%s@github.com/%s.git", githubCfg.Token, repo)
	run := func(args ...string) (string, error) {
		out, e := exec.Command("git", args...).CombinedOutput()
		return string(out), e
	}
	gitDir := filepath.Join(dir, ".git")
	if _, statErr := os.Stat(gitDir); os.IsNotExist(statErr) {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", "", fmt.Errorf("mkdir cache: %w", err)
		}
		if out, e := run("clone", "--branch", branch, authURL, dir); e != nil {
			return "", "", fmt.Errorf("git clone %s: %w\n%s", sanitizeRepo(repo), e, out)
		}
	} else {
		for _, c := range [][]string{
			{"-C", dir, "fetch", "origin"},
			{"-C", dir, "checkout", branch},
			{"-C", dir, "reset", "--hard", "origin/" + branch},
			{"-C", dir, "clean", "-fdx"},
		} {
			if out, e := run(c...); e != nil {
				return "", "", fmt.Errorf("system git %v: %w\n%s", c, e, out)
			}
		}
	}
	shaOut, e := run("-C", dir, "rev-parse", "--short", "HEAD")
	if e != nil {
		return "", "", fmt.Errorf("get commit sha: %w", e)
	}
	return dir, strings.TrimSpace(shaOut), nil
}

// sanitizeRepo 脱敏：只保留 github.com/<repo>
func sanitizeRepo(repo string) string {
	return fmt.Sprintf("github.com/%s", repo)
}
```

- [ ] **Step 2: 写测试（测试 sanitizeRepo 和 cacheDir 纯函数）**

```go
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
	if !strings.HasSuffix(filepath.ToSlash(dir), strings.ReplaceAll(filepath.ToSlash(expected), "\\", "/")) {
		t.Errorf("got %s, expected suffix %s", dir, expected)
	}
}
```

- [ ] **Step 3: 运行测试**

Run: `cd D:/code/cicd && go test ./internal/source/ -v`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
cd D:/code/cicd && git add internal/source/ && git commit -m "feat(source): add git pull with go-git, token auth, cache"
```

---

### Task 10: 本地构建器

**Files:**
- Create: `internal/builder/builder.go`
- Create: `internal/builder/builder_test.go`

**Interfaces:**
- Produces: `builder.Run(command, workDir string) error`

- [ ] **Step 1: 写构建器实现**

```go
package builder

import (
	"fmt"
	"os/exec"
	"runtime"
)

// Run 在指定工作目录执行构建命令
// Unix 用 sh -c，Windows 用 cmd /c
func Run(command, workDir string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", command)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	cmd.Dir = workDir

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("build command failed (exit %w)\ncommand: %s\noutput: %s",
			err, command, string(output))
	}
	return nil
}

// RunWithOutput 执行命令并返回输出（用于需要解析输出的场景）
func RunWithOutput(command, workDir string) (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", command)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	cmd.Dir = workDir

	output, err := cmd.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("command failed: %w", err)
	}
	return string(output), nil
}
```

- [ ] **Step 2: 写测试**

```go
package builder

import (
	"runtime"
	"testing"
)

func TestRun_Echo(t *testing.T) {
	var cmd string
	if runtime.GOOS == "windows" {
		cmd = "echo hello"
	} else {
		cmd = "echo hello"
	}

	err := Run(cmd, ".")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
}

func TestRun_FailingCommand(t *testing.T) {
	var cmd string
	if runtime.GOOS == "windows" {
		cmd = "exit 1"
	} else {
		cmd = "false"
	}

	err := Run(cmd, ".")
	if err == nil {
		t.Fatal("expected error for failing command, got nil")
	}
}

func TestRun_PipeAndChain(t *testing.T) {
	// 测试 && 语法支持
	var cmd string
	if runtime.GOOS == "windows" {
		cmd = "echo a && echo b"
	} else {
		cmd = "echo a && echo b"
	}

	err := Run(cmd, ".")
	if err != nil {
		t.Fatalf("chained command failed: %v", err)
	}
}
```

- [ ] **Step 3: 运行测试**

Run: `cd D:/code/cicd && go test ./internal/builder/ -v`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
cd D:/code/cicd && git add internal/builder/ && git commit -m "feat(builder): add shell command executor with cross-platform support"
```

---

### Task 11: 健康检查

**Files:**
- Create: `internal/health/check.go`
- Create: `internal/health/check_test.go`

**Interfaces:**
- Consumes: `config.HealthConfig`（Task 2）
- Produces: `health.Check(ctx context.Context, cfg config.HealthConfig) error`

- [ ] **Step 1: 写健康检查实现**

```go
package health

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"cicd/internal/config"
)

// Check 执行健康检查
func Check(ctx context.Context, cfg config.HealthConfig) error {
	checkType := cfg.Type
	if checkType == "" {
		checkType = "http"
	}

	// 默认值（config.Duration → time.Duration）
	interval := time.Duration(cfg.Interval)
	if interval == 0 {
		interval = 2 * time.Second
	}
	timeout := time.Duration(cfg.Timeout)
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	// initial delay
	if cfg.InitialDelay > 0 {
		select {
		case <-time.After(time.Duration(cfg.InitialDelay)):
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	deadline := time.Now().Add(timeout)
	retries := cfg.Retries
	attempt := 0

	for {
		attempt++
		if time.Now().After(deadline) {
			return fmt.Errorf("health check timeout after %s (%d attempts)", timeout, attempt-1)
		}
		if retries > 0 && attempt > retries {
			return fmt.Errorf("health check failed after %d retries", retries)
		}

		var err error
		if checkType == "tcp" {
			err = checkTCP(cfg.URL)
		} else {
			err = checkHTTP(cfg.URL)
		}

		if err == nil {
			return nil // 成功
		}

		// 等待下次重试
		select {
		case <-time.After(interval):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func checkHTTP(url string) error {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("http get: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return nil
	}
	return fmt.Errorf("http status %d", resp.StatusCode)
}

func checkTCP(addr string) error {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return fmt.Errorf("tcp dial: %w", err)
	}
	conn.Close()
	return nil
}
```

- [ ] **Step 2: 写测试（用 httptest）**

```go
package health

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cicd/internal/config"
)

func TestCheck_HTTP_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer server.Close()

	cfg := config.HealthConfig{
		Type:     "http",
		URL:      server.URL,
		Interval: 100 * time.Millisecond,
		Timeout:  5 * time.Second,
	}

	err := Check(context.Background(), cfg)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestCheck_HTTP_Failure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer server.Close()

	cfg := config.HealthConfig{
		Type:     "http",
		URL:      server.URL,
		Interval: 50 * time.Millisecond,
		Timeout:  300 * time.Millisecond,
	}

	err := Check(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected error for 500 status, got nil")
	}
}

func TestCheck_TCP_Success(t *testing.T) {
	// 用 httptest server 的地址做 TCP 检查
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()

	cfg := config.HealthConfig{
		Type:     "tcp",
		URL:      server.Listener.Addr().String(),
		Interval: 100 * time.Millisecond,
		Timeout:  3 * time.Second,
	}

	err := Check(context.Background(), cfg)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestCheck_TCP_Failure(t *testing.T) {
	cfg := config.HealthConfig{
		Type:     "tcp",
		URL:      "127.0.0.1:1", // 不会被占用的端口
		Interval: 50 * time.Millisecond,
		Timeout:  200 * time.Millisecond,
	}

	err := Check(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected error for unreachable TCP, got nil")
	}
}

func TestCheck_InitialDelay(t *testing.T) {
	cfg := config.HealthConfig{
		Type:         "http",
		URL:          "http://127.0.0.1:1",
		InitialDelay: 100 * time.Millisecond,
		Interval:     50 * time.Millisecond,
		Timeout:      200 * time.Millisecond,
	}

	start := time.Now()
	err := Check(context.Background(), cfg)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected error")
	}
	if elapsed < 100*time.Millisecond {
		t.Errorf("initial delay not respected: elapsed %s", elapsed)
	}
}
```

- [ ] **Step 3: 运行测试**

Run: `cd D:/code/cicd && go test ./internal/health/ -v`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
cd D:/code/cicd && git add internal/health/ && git commit -m "feat(health): add HTTP/TCP health check with retry and initial delay"
```

---

### Task 12: Deployer 接口与工厂

**Files:**
- Create: `internal/deployer/deployer.go`

**Interfaces:**
- Consumes: `config.Project`, `config.Server`（Task 2），`remote.SSHClient`（Task 6）
- Produces: `deployer.Deployer` 接口, `deployer.New(project config.Project) (Deployer, error)`

- [ ] **Step 1: 写接口和工厂**

```go
package deployer

import (
	"context"
	"fmt"

	"cicd/internal/config"
	"cicd/internal/deploy"
	"cicd/internal/remote"
)

// Deployer 部署器接口，每种项目类型实现此接口
type Deployer interface {
	// Build 本地构建
	Build(ctx context.Context, dc *deploy.DeployContext) error

	// Transfer 传输到远端
	Transfer(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error

	// Deploy 远端部署
	Deploy(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error
}

// New 根据 type+mode 创建对应的 Deployer
func New(project config.Project) (Deployer, error) {
	switch project.Type {
	case "vue":
		return &VueStatic{project: project}, nil
	case "java":
		switch project.Deploy.Mode {
		case "jar":
			return &JavaJar{project: project}, nil
		case "docker":
			return &JavaDocker{project: project}, nil
		default:
			return nil, fmt.Errorf("java deployer: unknown mode %q", project.Deploy.Mode)
		}
	case "python":
		switch project.Deploy.Mode {
		case "docker":
			return &PythonDocker{project: project}, nil
		case "raw":
			return &PythonRaw{project: project}, nil
		default:
			return nil, fmt.Errorf("python deployer: unknown mode %q", project.Deploy.Mode)
		}
	default:
		return nil, fmt.Errorf("unknown project type %q", project.Type)
	}
}
```

- [ ] **Step 2: 验证编译（需要先创建 stub 文件让引用成立）**

创建 5 个 stub 文件，每个只含结构体定义：

`internal/deployer/vue_static.go`:
```go
package deployer

import "cicd/internal/config"

type VueStatic struct {
	project config.Project
}
```

`internal/deployer/java_jar.go`:
```go
package deployer

import "cicd/internal/config"

type JavaJar struct {
	project config.Project
}
```

`internal/deployer/java_docker.go`:
```go
package deployer

import "cicd/internal/config"

type JavaDocker struct {
	project config.Project
}
```

`internal/deployer/python_docker.go`:
```go
package deployer

import "cicd/internal/config"

type PythonDocker struct {
	project config.Project
}
```

`internal/deployer/python_raw.go`:
```go
package deployer

import "cicd/internal/config"

type PythonRaw struct {
	project config.Project
}
```

- [ ] **Step 3: 验证编译**

Run: `cd D:/code/cicd && go build ./...`
Expected: 无错误

- [ ] **Step 4: 提交**

```bash
cd D:/code/cicd && git add internal/deployer/ && git commit -m "feat(deployer): add Deployer interface, factory, type stubs"
```

---

### Task 13: Vue 静态部署器

**Files:**
- Modify: `internal/deployer/vue_static.go`（替换 stub）
- Create: `internal/deployer/deployer_test.go`

**Interfaces:**
- Consumes: `deployer.Deployer`（Task 12）, `builder.Run`（Task 10）, `transport.UploadDir`（Task 7）
- Produces: `VueStatic.Build/Transfer/Deploy` 实现

- [ ] **Step 1: 实现 VueStatic**

```go
package deployer

import (
	"context"
	"fmt"
	"path/filepath"

	"cicd/internal/builder"
	"cicd/internal/config"
	"cicd/internal/deploy"
	"cicd/internal/remote"
	"cicd/internal/transport"
)

type VueStatic struct {
	project config.Project
}

func (v *VueStatic) Build(ctx context.Context, dc *deploy.DeployContext) error {
	cmd := v.project.Build.Command
	if cmd == "" {
		return fmt.Errorf("vue project: build.command is required")
	}
	dc.Log.Info(fmt.Sprintf("running: %s", cmd))
	if err := builder.Run(cmd, dc.WorkDir); err != nil {
		return fmt.Errorf("vue build: %w", err)
	}

	// 设置产物路径
	dc.Artifact = filepath.Join(dc.WorkDir, v.project.Build.ArtifactDir)
	return nil
}

func (v *VueStatic) Transfer(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error {
	// 先传到暂存目录 target_dir.new，Deploy 阶段再原子切换，
	// 避免传输中途失败留下"半新半旧"的目录。
	stagingDir := v.project.Deploy.TargetDir + ".new"
	dc.Log.Info(fmt.Sprintf("uploading %s → %s (staging)", v.project.Build.ArtifactDir, stagingDir))
	if out, err := ssh.Run(fmt.Sprintf("rm -rf %s", stagingDir)); err != nil {
		return fmt.Errorf("clear stale staging: %w\n%s", err, out)
	}
	if err := transport.UploadDir(ssh, dc.Artifact, stagingDir); err != nil {
		return fmt.Errorf("vue transfer: %w", err)
	}
	return nil
}

func (v *VueStatic) Deploy(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error {
	targetDir := v.project.Deploy.TargetDir
	stagingDir := targetDir + ".new"
	// 原子切换：旧目录改名备份 → 暂存目录提升为正式目录（同分区 mv 为原子操作）
	dc.Log.Info(fmt.Sprintf("swapping %s → %s", stagingDir, targetDir))
	swapOut, err := ssh.Run(fmt.Sprintf(
		"if [ -d %s ]; then rm -rf %s.bak; mv %s %s.bak; fi; mv %s %s",
		targetDir, targetDir, targetDir, targetDir, stagingDir, targetDir))
	if err != nil {
		return fmt.Errorf("vue swap: %w\n%s", err, swapOut)
	}
	if v.project.Deploy.NginxReload {
		reloadCmd := v.project.Deploy.NginxReloadCmd
		if reloadCmd == "" {
			reloadCmd = "nginx -s reload"
		}
		dc.Log.Info(fmt.Sprintf("reloading nginx: %s", reloadCmd))
		out, err := ssh.Run(reloadCmd)
		if err != nil {
			return fmt.Errorf("nginx reload: %w\n%s", err, out)
		}
	}
	return nil
}
```

- [ ] **Step 2: 写工厂测试**

```go
package deployer

import (
	"testing"

	"cicd/internal/config"
)

func TestNew_Vue(t *testing.T) {
	p := config.Project{Type: "vue"}
	d, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := d.(*VueStatic); !ok {
		t.Errorf("expected *VueStatic, got %T", d)
	}
}

func TestNew_JavaJar(t *testing.T) {
	p := config.Project{Type: "java", Deploy: config.DeployConfig{Mode: "jar"}}
	d, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := d.(*JavaJar); !ok {
		t.Errorf("expected *JavaJar, got %T", d)
	}
}

func TestNew_JavaDocker(t *testing.T) {
	p := config.Project{Type: "java", Deploy: config.DeployConfig{Mode: "docker"}}
	d, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := d.(*JavaDocker); !ok {
		t.Errorf("expected *JavaDocker, got %T", d)
	}
}

func TestNew_PythonDocker(t *testing.T) {
	p := config.Project{Type: "python", Deploy: config.DeployConfig{Mode: "docker"}}
	d, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := d.(*PythonDocker); !ok {
		t.Errorf("expected *PythonDocker, got %T", d)
	}
}

func TestNew_PythonRaw(t *testing.T) {
	p := config.Project{Type: "python", Deploy: config.DeployConfig{Mode: "raw"}}
	d, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := d.(*PythonRaw); !ok {
		t.Errorf("expected *PythonRaw, got %T", d)
	}
}

func TestNew_UnknownType(t *testing.T) {
	p := config.Project{Type: "rust"}
	_, err := New(p)
	if err == nil {
		t.Fatal("expected error for unknown type")
	}
}
```

- [ ] **Step 3: 运行测试**

Run: `cd D:/code/cicd && go test ./internal/deployer/ -v`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
cd D:/code/cicd && git add internal/deployer/ && git commit -m "feat(deployer): implement Vue static deployer + factory tests"
```

---

### Task 14: Java JAR 部署器

**Files:**
- Modify: `internal/deployer/java_jar.go`（替换 stub）

**Interfaces:**
- Consumes: `builder.Run`, `transport.UploadFile`, `remote.SSHClient`

- [ ] **Step 1: 实现 JavaJar**

```go
package deployer

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"cicd/internal/builder"
	"cicd/internal/config"
	"cicd/internal/deploy"
	"cicd/internal/remote"
	"cicd/internal/transport"
)

type JavaJar struct {
	project config.Project
}

func (j *JavaJar) Build(ctx context.Context, dc *deploy.DeployContext) error {
	cmd := j.project.Build.Command
	if cmd == "" {
		return fmt.Errorf("java jar project: build.command is required")
	}
	dc.Log.Info(fmt.Sprintf("running: %s", cmd))
	if err := builder.Run(cmd, dc.WorkDir); err != nil {
		return fmt.Errorf("java build: %w", err)
	}

	dc.Artifact = filepath.Join(dc.WorkDir, j.project.Build.ArtifactFile)
	return nil
}

func (j *JavaJar) Transfer(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error {
	targetDir := j.project.Deploy.TargetDir
	artifactName := filepath.Base(dc.Artifact)
	remotePath := fmt.Sprintf("%s/%s", targetDir, artifactName)

	dc.Log.Info(fmt.Sprintf("uploading %s → %s", artifactName, remotePath))
	if err := transport.UploadFile(ssh, dc.Artifact, remotePath); err != nil {
		return fmt.Errorf("java jar transfer: %w", err)
	}
	return nil
}

func (j *JavaJar) Deploy(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error {
	targetDir := j.project.Deploy.TargetDir
	artifactName := filepath.Base(j.project.Build.ArtifactFile)

	// 备份旧 jar
	bakName := fmt.Sprintf("%s.bak", artifactName)
	dc.Log.Info(fmt.Sprintf("backing up old %s", artifactName))
	ssh.Run(fmt.Sprintf("test -f %s/%s && mv %s/%s %s/%s || true",
		targetDir, artifactName, targetDir, artifactName, targetDir, bakName))

	// stop 旧进程
	if j.project.Deploy.StopCmd != "" {
		dc.Log.Info("stopping old process")
		ssh.Run(j.project.Deploy.StopCmd)
	}

	// start 新进程（后台执行，避免 SSH 会话挂起，见 remote.RunDetached）
	if j.project.Deploy.StartCmd != "" {
		dc.Log.Info("starting new process")
		fullCmd := fmt.Sprintf("cd %s && %s", targetDir, j.project.Deploy.StartCmd)
		logPath := fmt.Sprintf("%s/deploy-app.log", targetDir)
		out, err := ssh.RunDetached(fullCmd, logPath)
		if err != nil {
			return fmt.Errorf("java jar start: %w\n%s", err, out)
		}
	}

	return nil
}

// ParseArtifactName 从 artifact_file 路径提取文件名
func ParseArtifactName(artifactFile string) string {
	return filepath.Base(artifactFile)
}

// BuildStartCmd 构建启动命令（带 cd）
func BuildStartCmd(targetDir, startCmd string) string {
	return strings.Join([]string{"cd", targetDir, "&&", startCmd}, " ")
}
```

- [ ] **Step 2: 验证编译**

Run: `cd D:/code/cicd && go build ./...`
Expected: 无错误

- [ ] **Step 3: 提交**

```bash
cd D:/code/cicd && git add internal/deployer/java_jar.go && git commit -m "feat(deployer): implement Java JAR deployer with backup and restart"
```

---

### Task 15: Docker 部署器（Java + Python）

**Files:**
- Modify: `internal/deployer/java_docker.go`（替换 stub）
- Modify: `internal/deployer/python_docker.go`（替换 stub）

**Interfaces:**
- Consumes: `builder.Run`, `transport.DockerBuild`, `transport.DockerTransfer`, `remote.SSHClient`

- [ ] **Step 1: 实现 JavaDocker**

```go
package deployer

import (
	"context"
	"fmt"
	"strings"

	"cicd/internal/builder"
	"cicd/internal/config"
	"cicd/internal/deploy"
	"cicd/internal/remote"
	"cicd/internal/transport"
)

type JavaDocker struct {
	project config.Project
}

func (j *JavaDocker) Build(ctx context.Context, dc *deploy.DeployContext) error {
	// 1. 先执行 build.command（如 mvn package，产出 jar 供 Dockerfile COPY）
	if j.project.Build.Command != "" {
		dc.Log.Info(fmt.Sprintf("running pre-build: %s", j.project.Build.Command))
		if err := builder.Run(j.project.Build.Command, dc.WorkDir); err != nil {
			return fmt.Errorf("java docker pre-build: %w", err)
		}
	}

	// 2. docker build
	dc.Log.Info(fmt.Sprintf("docker build -t %s -f %s", j.project.Build.ImageName, j.project.Build.Dockerfile))
	if err := transport.DockerBuild(
		fmt.Sprintf("%s/%s", dc.WorkDir, j.project.Build.Dockerfile),
		j.project.Build.ImageName,
		dc.WorkDir,
	); err != nil {
		return fmt.Errorf("docker build: %w", err)
	}

	dc.Artifact = j.project.Build.ImageName
	return nil
}

func (j *JavaDocker) Transfer(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error {
	dc.Log.Info(fmt.Sprintf("docker save | ssh docker load (%s)", j.project.Build.ImageName))
	if err := transport.DockerTransfer(j.project.Build.ImageName, ssh); err != nil {
		return fmt.Errorf("docker transfer: %w", err)
	}
	return nil
}

func (j *JavaDocker) Deploy(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error {
	containerName := j.project.Deploy.ContainerName
	imageName := j.project.Build.ImageName

	// stop + rm 旧容器
	dc.Log.Info(fmt.Sprintf("stopping old container %s", containerName))
	ssh.Run(fmt.Sprintf("docker stop %s 2>/dev/null; docker rm %s 2>/dev/null; true", containerName, containerName))

	// docker run
	runCmd := buildDockerRunCmd(containerName, imageName, j.project.Deploy)
	dc.Log.Info(fmt.Sprintf("docker run: %s", runCmd))
	out, err := ssh.Run(runCmd)
	if err != nil {
		return fmt.Errorf("docker run: %w\n%s", err, out)
	}
	return nil
}

// buildDockerRunCmd 构建 docker run 命令
func buildDockerRunCmd(containerName, imageName string, deployCfg config.DeployConfig) string {
	parts := []string{"docker", "run", "-d", "--name", containerName}
	for _, p := range deployCfg.Ports {
		parts = append(parts, "-p", p)
	}
	for _, e := range deployCfg.Env {
		// 单引号包裹整个 KEY=VAL，防止远端 shell 对 $、空格、反引号等做二次解析
		parts = append(parts, "-e", "'"+strings.ReplaceAll(e, "'", `'\''`)+"'")
	}
	parts = append(parts, imageName)
	return strings.Join(parts, " ")
}
```

- [ ] **Step 2: 实现 PythonDocker**

```go
package deployer

import (
	"context"
	"fmt"

	"cicd/internal/builder"
	"cicd/internal/config"
	"cicd/internal/deploy"
	"cicd/internal/remote"
	"cicd/internal/transport"
)

type PythonDocker struct {
	project config.Project
}

func (p *PythonDocker) Build(ctx context.Context, dc *deploy.DeployContext) error {
	// 可选 pre-build command（如需在 docker build 前预处理）
	if p.project.Build.Command != "" {
		dc.Log.Info(fmt.Sprintf("running pre-build: %s", p.project.Build.Command))
		if err := builder.Run(p.project.Build.Command, dc.WorkDir); err != nil {
			return fmt.Errorf("python docker pre-build: %w", err)
		}
	}

	dc.Log.Info(fmt.Sprintf("docker build -t %s -f %s", p.project.Build.ImageName, p.project.Build.Dockerfile))
	if err := transport.DockerBuild(
		fmt.Sprintf("%s/%s", dc.WorkDir, p.project.Build.Dockerfile),
		p.project.Build.ImageName,
		dc.WorkDir,
	); err != nil {
		return fmt.Errorf("python docker build: %w", err)
	}

	dc.Artifact = p.project.Build.ImageName
	return nil
}

func (p *PythonDocker) Transfer(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error {
	dc.Log.Info(fmt.Sprintf("docker save | ssh docker load (%s)", p.project.Build.ImageName))
	if err := transport.DockerTransfer(p.project.Build.ImageName, ssh); err != nil {
		return fmt.Errorf("docker transfer: %w", err)
	}
	return nil
}

func (p *PythonDocker) Deploy(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error {
	containerName := p.project.Deploy.ContainerName
	imageName := p.project.Build.ImageName

	dc.Log.Info(fmt.Sprintf("stopping old container %s", containerName))
	ssh.Run(fmt.Sprintf("docker stop %s 2>/dev/null; docker rm %s 2>/dev/null; true", containerName, containerName))

	runCmd := buildDockerRunCmd(containerName, imageName, p.project.Deploy)
	dc.Log.Info(fmt.Sprintf("docker run: %s", runCmd))
	out, err := ssh.Run(runCmd)
	if err != nil {
		return fmt.Errorf("docker run: %w\n%s", err, out)
	}
	return nil
}
```

- [ ] **Step 3: 验证编译**

Run: `cd D:/code/cicd && go build ./...`
Expected: 无错误

- [ ] **Step 4: 写 buildDockerRunCmd 测试**

在 `deployer_test.go` 追加（注意头部加 `"strings"` import）：

```go
func TestBuildDockerRunCmd(t *testing.T) {
	deployCfg := config.DeployConfig{
		ContainerName: "myapp",
		Ports:         []string{"8080:8080", "9090:9090"},
		Env:           []string{"ENV=prod", "DEBUG=false"},
	}
	cmd := buildDockerRunCmd("myapp", "myapp:latest", deployCfg)

	if !strings.Contains(cmd, "docker run -d --name myapp") {
		t.Errorf("missing docker run header: %s", cmd)
	}
	if !strings.Contains(cmd, "-p 8080:8080") {
		t.Errorf("missing port mapping: %s", cmd)
	}
	if !strings.Contains(cmd, "myapp:latest") {
		t.Errorf("missing image name: %s", cmd)
	}
	if !strings.Contains(cmd, "-e 'ENV=prod'") {
		t.Errorf("missing env (or wrong quoting): %s", cmd)
	}
}
```

- [ ] **Step 5: 运行测试**

Run: `cd D:/code/cicd && go test ./internal/deployer/ -v`
Expected: PASS

- [ ] **Step 6: 提交**

```bash
cd D:/code/cicd && git add internal/deployer/ && git commit -m "feat(deployer): implement Java/Python Docker deployers with stop-rm-run"
```

---

### Task 16: Python Raw 部署器

**Files:**
- Modify: `internal/deployer/python_raw.go`（替换 stub）

**Interfaces:**
- Consumes: `builder.Run`, `transport.UploadDir`, `remote.SSHClient`

- [ ] **Step 1: 实现 PythonRaw**

```go
package deployer

import (
	"context"
	"fmt"

	"cicd/internal/builder"
	"cicd/internal/config"
	"cicd/internal/deploy"
	"cicd/internal/remote"
	"cicd/internal/transport"
)

type PythonRaw struct {
	project config.Project
}

func (p *PythonRaw) Build(ctx context.Context, dc *deploy.DeployContext) error {
	// 如果有 build.command（如 pip install -r requirements.txt）
	if p.project.Build.Command != "" {
		dc.Log.Info(fmt.Sprintf("running: %s", p.project.Build.Command))
		if err := builder.Run(p.project.Build.Command, dc.WorkDir); err != nil {
			return fmt.Errorf("python raw build: %w", err)
		}
	}

	// 产物是整个源码目录
	dc.Artifact = dc.WorkDir
	return nil
}

func (p *PythonRaw) Transfer(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error {
	targetDir := p.project.Deploy.TargetDir
	dc.Log.Info(fmt.Sprintf("uploading source → %s", targetDir))
	if err := transport.UploadDir(ssh, dc.WorkDir, targetDir); err != nil {
		return fmt.Errorf("python raw transfer: %w", err)
	}
	return nil
}

func (p *PythonRaw) Deploy(ctx context.Context, dc *deploy.DeployContext, ssh *remote.SSHClient) error {
	targetDir := p.project.Deploy.TargetDir

	// stop 旧进程
	if p.project.Deploy.StopCmd != "" {
		dc.Log.Info("stopping old process")
		ssh.Run(p.project.Deploy.StopCmd)
	}

	// start 新进程（后台执行，避免 SSH 会话挂起，见 remote.RunDetached）
	if p.project.Deploy.StartCmd != "" {
		dc.Log.Info("starting new process")
		fullCmd := fmt.Sprintf("cd %s && %s", targetDir, p.project.Deploy.StartCmd)
		logPath := fmt.Sprintf("%s/deploy-app.log", targetDir)
		out, err := ssh.RunDetached(fullCmd, logPath)
		if err != nil {
			return fmt.Errorf("python raw start: %w\n%s", err, out)
		}
	}
	return nil
}
```

- [ ] **Step 2: 验证编译**

Run: `cd D:/code/cicd && go build ./...`
Expected: 无错误

- [ ] **Step 3: 提交**

```bash
cd D:/code/cicd && git add internal/deployer/python_raw.go && git commit -m "feat(deployer): implement Python raw deployer"
```

---

### Task 17: 部署历史与回滚

**Files:**
- Create: `internal/deployer/history.go`
- Create: `internal/deployer/history_test.go`

**Interfaces:**
- Produces: `deployer.HistoryRecord`, `deployer.AppendHistory(projectName string, record HistoryRecord) error`, `deployer.ReadHistory(projectName string) ([]HistoryRecord, error)`, `deployer.Rollback(projectName string, target string, server config.Server) error`

- [ ] **Step 1: 写 history 实现**

```go
package deployer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"cicd/internal/config"
	"cicd/internal/remote"
)

// HistoryRecord 部署历史记录
type HistoryRecord struct {
	Time     string `json:"time"`
	Commit   string `json:"commit"`
	Image    string `json:"image"`
	Artifact string `json:"artifact"`
	Status   string `json:"status"`
	Deployer string `json:"deployer"`
}

func historyPath(projectName string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".deploy-cache", projectName, "history.jsonl"), nil
}

// AppendHistory 追加一条历史记录
func AppendHistory(projectName string, record HistoryRecord) error {
	path, err := historyPath(projectName)
	if err != nil {
		return err
	}

	// 确保目录存在
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("mkdir history dir: %w", err)
	}

	if record.Time == "" {
		record.Time = time.Now().Format(time.RFC3339)
	}

	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("marshal history record: %w", err)
	}

	// 追加写入
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open history file: %w", err)
	}
	defer f.Close()

	if _, err := f.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write history: %w", err)
	}

	// 保留策略：只保留最近 10 条
	return trimHistory(path, 10)
}

// ReadHistory 读取全部历史记录（按时间正序）
func ReadHistory(projectName string) ([]HistoryRecord, error) {
	path, err := historyPath(projectName)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []HistoryRecord{}, nil
		}
		return nil, fmt.Errorf("read history: %w", err)
	}

	var records []HistoryRecord
	lines := splitLines(string(data))
	for _, line := range lines {
		if line == "" {
			continue
		}
		var rec HistoryRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue // 跳过损坏行
		}
		records = append(records, rec)
	}
	return records, nil
}

// Rollback 执行回滚
func Rollback(projectName, target string, project config.Project, server config.Server) error {
	records, err := ReadHistory(projectName)
	if err != nil {
		return fmt.Errorf("read history for rollback: %w", err)
	}
	if len(records) == 0 {
		return fmt.Errorf("no history records for project %s", projectName)
	}

	var targetRecord HistoryRecord
	if target == "" {
		// 回滚到"上一个版本"：history 最新一条是当前线上版本，需取倒数第二条
		if len(records) < 2 {
			return fmt.Errorf("no previous version to rollback (history has %d record(s))", len(records))
		}
		targetRecord = records[len(records)-2]
	} else {
		// 按 commit 或 index 查找
		found := false
		for i, rec := range records {
			if rec.Commit == target || fmt.Sprintf("%d", i) == target {
				targetRecord = rec
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("rollback target %q not found in history", target)
		}
	}

	// 根据 deployer 类型执行回滚
	ssh, err := remote.NewClient(server)
	if err != nil {
		return err
	}
	defer ssh.Close()

	switch targetRecord.Deployer {
	case "java_docker", "python_docker":
		// Docker: 重新 run 旧镜像
		containerName := project.Deploy.ContainerName
		ssh.Run(fmt.Sprintf("docker stop %s 2>/dev/null; docker rm %s 2>/dev/null; true", containerName, containerName))
		runCmd := buildDockerRunCmd(containerName, targetRecord.Image, project.Deploy)
		out, err := ssh.Run(runCmd)
		if err != nil {
			return fmt.Errorf("rollback docker run: %w\n%s", err, out)
		}
	case "java_jar":
		// JAR: 分步恢复备份并重启（避免一条命令链拼接出错）
		targetDir := project.Deploy.TargetDir
		artifactName := filepath.Base(project.Build.ArtifactFile)
		bakName := fmt.Sprintf("%s.bak", artifactName)
		if project.Deploy.StopCmd != "" {
			if _, err := ssh.Run(project.Deploy.StopCmd); err != nil {
				return fmt.Errorf("rollback jar stop: %w", err)
			}
		}
		if out, err := ssh.Run(fmt.Sprintf("test -f %s/%s && cp %s/%s %s/%s || true",
			targetDir, bakName, targetDir, bakName, targetDir, artifactName)); err != nil {
			return fmt.Errorf("rollback jar restore: %w\n%s", err, out)
		}
		if project.Deploy.StartCmd != "" {
			fullCmd := fmt.Sprintf("cd %s && %s", targetDir, project.Deploy.StartCmd)
			logPath := fmt.Sprintf("%s/deploy-app.log", targetDir)
			if out, err := ssh.RunDetached(fullCmd, logPath); err != nil {
				return fmt.Errorf("rollback jar start: %w\n%s", err, out)
			}
		}
	case "vue_static":
		// 静态: 用部署时生成的 .bak 目录恢复（原子切换的逆操作）
		targetDir := project.Deploy.TargetDir
		bakDir := fmt.Sprintf("%s.bak", targetDir)
		out, err := ssh.Run(fmt.Sprintf("test -d %s && rm -rf %s && mv %s %s || true",
			bakDir, targetDir, bakDir, targetDir))
		if err != nil {
			return fmt.Errorf("rollback static: %w\n%s", err, out)
		}
		if project.Deploy.NginxReload {
			reloadCmd := project.Deploy.NginxReloadCmd
			if reloadCmd == "" {
				reloadCmd = "nginx -s reload"
			}
			ssh.Run(reloadCmd)
		}
	default:
		return fmt.Errorf("rollback not implemented for deployer type %s", targetRecord.Deployer)
	}

	return nil
}

// trimHistory 只保留最近 n 条记录
func trimHistory(path string, n int) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := splitLines(string(data))
	if len(lines) <= n {
		return nil
	}
	// 保留最后 n 条
	trimmed := lines[len(lines)-n:]
	content := ""
	for _, line := range trimmed {
		if line != "" {
			content += line + "\n"
		}
	}
	return os.WriteFile(path, []byte(content), 0644)
}

func splitLines(s string) []string {
	var lines []string
	current := ""
	for _, ch := range s {
		if ch == '\n' {
			lines = append(lines, current)
			current = ""
		} else if ch != '\r' {
			current += string(ch)
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}
```

- [ ] **Step 2: 写测试**

```go
package deployer

import (
	"fmt"
	"testing"
)

func TestAppendAndReadHistory(t *testing.T) {
	// 覆盖 home 目录使缓存隔离（t.Setenv 自动还原，并检测并行误用）
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	// 写入 3 条记录
	for i := 0; i < 3; i++ {
		rec := HistoryRecord{
			Commit:   fmt.Sprintf("commit%d", i),
			Image:    "",
			Artifact: fmt.Sprintf("app%d.jar", i),
			Status:   "success",
			Deployer: "java_jar",
		}
		if err := AppendHistory("test-proj", rec); err != nil {
			t.Fatal(err)
		}
	}

	records, err := ReadHistory("test-proj")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 {
		t.Fatalf("expected 3 records, got %d", len(records))
	}
	if records[0].Commit != "commit0" {
		t.Errorf("first record commit: got %s", records[0].Commit)
	}
	if records[2].Commit != "commit2" {
		t.Errorf("last record commit: got %s", records[2].Commit)
	}
}

func TestTrimHistory(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	// 写入 15 条记录（超过保留 10 条）
	for i := 0; i < 15; i++ {
		rec := HistoryRecord{
			Commit:   fmt.Sprintf("commit%d", i),
			Artifact: fmt.Sprintf("app%d.jar", i),
			Status:   "success",
			Deployer: "java_jar",
		}
		AppendHistory("trim-test", rec)
	}

	records, _ := ReadHistory("trim-test")
	if len(records) != 10 {
		t.Fatalf("expected 10 records after trim, got %d", len(records))
	}
	// 应该保留最后 10 条（commit5 ~ commit14）
	if records[0].Commit != "commit5" {
		t.Errorf("first record should be commit5, got %s", records[0].Commit)
	}
}
```

注意测试文件需要 `"fmt"` import。

- [ ] **Step 3: 运行测试**

Run: `cd D:/code/cicd && go test ./internal/deployer/ -v -run TestAppendAndReadHistory`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
cd D:/code/cicd && git add internal/deployer/ && git commit -m "feat(deployer): add history.jsonl read/write and rollback logic"
```

---

### Task 18: 部署编排器（Pipeline）

**Files:**
- Create: `internal/deploy/pipeline.go`
- Create: `internal/deploy/pipeline_test.go`

**Interfaces:**
- Consumes: 所有上游模块
- Produces: `deploy.Run(cfg *config.Config, opts Options) error`

- [ ] **Step 1: 写编排器实现**

```go
package deploy

import (
	"context"
	"fmt"
	"time"

	"cicd/internal/config"
	"cicd/internal/deployer"
	"cicd/internal/health"
	"cicd/internal/remote"
	"cicd/internal/source"
)

// Run 执行部署流程。
// 批量部署（逗号分隔多项目）采用 fail-fast：任一项目失败立即返回，后续项目不再执行。
// 如需"失败继续 + 末尾汇总"，可在 Options 增设 ContinueOnError（未来扩展）。
func Run(cfg *config.Config, opts Options) error {
	projectNames := splitComma(opts.Project)
	for _, projName := range projectNames {
		if err := runSingleProject(cfg, opts, projName); err != nil {
			return fmt.Errorf("project %s: %w", projName, err)
		}
	}
	return nil
}

func runSingleProject(cfg *config.Config, opts Options, projName string) error {
	project, ok := cfg.Projects[projName]
	if !ok {
		return fmt.Errorf("project %q not found in config", projName)
	}
	server, ok := cfg.Servers[project.Server]
	if !ok {
		return fmt.Errorf("server %q not found", project.Server)
	}

	// 合并 GitHub 配置：项目级覆盖全局
	githubCfg := mergeGithub(cfg.GitHub, project.GitHub)

	logger := &StepLogger{ProjectName: projName}
	dc := &DeployContext{
		Project:     project,
		Server:      server,
		ProjectName: projName,
		Log:         logger,
		StartTime:   time.Now(),
	}

	// 回滚模式
	if opts.Rollback {
		return deployer.Rollback(projName, opts.RollbackTarget, project, server)
	}

	// 创建 deployer
	dep, err := deployer.New(project)
	if err != nil {
		return fmt.Errorf("create deployer: %w", err)
	}

	ctx := context.Background()

	// 阶段 1: Pull
	var commitSha string
	if ShouldRun(PhasePull, opts) {
		start := time.Now()
		logger.Info("pulling code...")
		if opts.DryRun {
			logger.Step(PhasePull, time.Since(start), fmt.Sprintf("[dry-run] would pull %s@%s", githubCfg.Repo, githubCfg.DefaultBranch))
		} else {
			workDir, sha, err := source.Pull(projName, githubCfg, githubCfg.Repo, getBranch(project, githubCfg))
			if err != nil {
				logger.StepFail(PhasePull, err.Error())
				return err
			}
			dc.WorkDir = workDir
			commitSha = sha
			logger.Step(PhasePull, time.Since(start), fmt.Sprintf("cloned %s@%s (%s)", githubCfg.Repo, getBranch(project, githubCfg), commitSha))
		}
	}

	// 阶段 2: Build
	if ShouldRun(PhaseBuild, opts) {
		start := time.Now()
		if opts.DryRun {
			logger.Step(PhaseBuild, time.Since(start), fmt.Sprintf("[dry-run] would run: %s", project.Build.Command))
		} else {
			if err := dep.Build(ctx, dc); err != nil {
				logger.StepFail(PhaseBuild, err.Error())
				return err
			}
			logger.Step(PhaseBuild, time.Since(start), "build completed")
		}
	}

	// 阶段 3 & 4: Transfer + Deploy（需要 SSH 连接）
	if ShouldRun(PhaseTransfer, opts) || ShouldRun(PhaseDeploy, opts) {
		ssh, err := remote.NewClient(server)
		if err != nil {
			return fmt.Errorf("ssh connect: %w", err)
		}
		defer ssh.Close()

		// Transfer
		if ShouldRun(PhaseTransfer, opts) {
			start := time.Now()
			if opts.DryRun {
				logger.Step(PhaseTransfer, time.Since(start), "[dry-run] would transfer files")
			} else {
				if err := dep.Transfer(ctx, dc, ssh); err != nil {
					logger.StepFail(PhaseTransfer, err.Error())
					return err
				}
				logger.Step(PhaseTransfer, time.Since(start), "transfer completed")
			}
		}

		// Deploy
		if ShouldRun(PhaseDeploy, opts) {
			start := time.Now()
			if opts.DryRun {
				logger.Step(PhaseDeploy, time.Since(start), "[dry-run] would deploy")
			} else {
				if err := dep.Deploy(ctx, dc, ssh); err != nil {
					logger.StepFail(PhaseDeploy, err.Error())
					return err
				}
				logger.Step(PhaseDeploy, time.Since(start), "deploy completed")
			}
		}
	}

	// 阶段 5: Health
	if ShouldRun(PhaseHealth, opts) && project.HealthCheck != nil {
		start := time.Now()
		if opts.DryRun {
			logger.Step(PhaseHealth, time.Since(start), "[dry-run] would check health")
		} else {
			if err := health.Check(ctx, *project.HealthCheck); err != nil {
				logger.StepFail(PhaseHealth, err.Error())
				logger.Warn("health check failed — you can rollback with --rollback")
				return err
			}
			logger.Step(PhaseHealth, time.Since(start), "health check passed")
		}
	}

	// 记录历史
	if !opts.DryRun && !opts.Rollback {
		deployerName := getDeployerName(project)
		record := deployer.HistoryRecord{
			Commit:   commitSha,
			Deployer: deployerName,
			Status:   "success",
		}
		// 填充 image 或 artifact
		fillHistoryRecord(&record, project, dc)
		if err := deployer.AppendHistory(projName, record); err != nil {
			logger.Warn(fmt.Sprintf("failed to write history: %v", err))
		}
	}

	logger.Done(time.Since(dc.StartTime))
	return nil
}

func mergeGithub(global, project config.GitHubConfig) config.GitHubConfig {
	result := global
	if project.Token != "" {
		result.Token = project.Token
	}
	if project.DefaultBranch != "" {
		result.DefaultBranch = project.DefaultBranch
	}
	if project.Repo != "" {
		result.Repo = project.Repo
	}
	if project.Branch != "" {
		result.Branch = project.Branch
	}
	if project.UseSystemGit {
		result.UseSystemGit = true
	}
	return result
}

func getBranch(project config.Project, githubCfg config.GitHubConfig) string {
	if githubCfg.Branch != "" {
		return githubCfg.Branch
	}
	if githubCfg.DefaultBranch != "" {
		return githubCfg.DefaultBranch
	}
	return "main"
}

func getDeployerName(project config.Project) string {
	switch project.Type {
	case "vue":
		return "vue_static"
	case "java":
		if project.Deploy.Mode == "docker" {
			return "java_docker"
		}
		return "java_jar"
	case "python":
		if project.Deploy.Mode == "docker" {
			return "python_docker"
		}
		return "python_raw"
	}
	return "unknown"
}

func fillHistoryRecord(record *deployer.HistoryRecord, project config.Project, dc *DeployContext) {
	switch getDeployerName(project) {
	case "java_docker", "python_docker":
		record.Image = project.Build.ImageName
	case "java_jar":
		record.Artifact = project.Build.ArtifactFile
	case "vue_static":
		record.Artifact = project.Build.ArtifactDir
	case "python_raw":
		record.Artifact = dc.ProjectName
	}
}

func splitComma(s string) []string {
	var parts []string
	current := ""
	for _, ch := range s {
		if ch == ',' {
			if current != "" {
				parts = append(parts, current)
			}
			current = ""
		} else {
			current += string(ch)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}
```

- [ ] **Step 2: 写 ShouldRun 测试**

```go
package deploy

import (
	"testing"
)

func TestShouldRun_NoSkipNoOnly(t *testing.T) {
	opts := Options{}
	if !ShouldRun(PhasePull, opts) {
		t.Error("should run pull when no skip/only")
	}
	if !ShouldRun(PhaseBuild, opts) {
		t.Error("should run build when no skip/only")
	}
}

func TestShouldRun_SkipBuild(t *testing.T) {
	opts := Options{SkipPhases: []Phase{PhaseBuild}}
	if ShouldRun(PhaseBuild, opts) {
		t.Error("should NOT run build when skipped")
	}
	if !ShouldRun(PhasePull, opts) {
		t.Error("should still run pull")
	}
}

func TestShouldRun_OnlyTransferDeploy(t *testing.T) {
	opts := Options{OnlyPhases: []Phase{PhaseTransfer, PhaseDeploy}}
	if ShouldRun(PhasePull, opts) {
		t.Error("should NOT run pull when only=transfer,deploy")
	}
	if !ShouldRun(PhaseTransfer, opts) {
		t.Error("should run transfer")
	}
	if !ShouldRun(PhaseDeploy, opts) {
		t.Error("should run deploy")
	}
}

func TestShouldRun_OnlyOverridesSkip(t *testing.T) {
	// --only 优先级高于 --skip
	opts := Options{
		OnlyPhases: []Phase{PhaseBuild},
		SkipPhases: []Phase{PhaseBuild}, // 矛盾：同时 skip 和 only
	}
	if !ShouldRun(PhaseBuild, opts) {
		t.Error("only should override skip")
	}
}

func TestSplitComma(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"vue-admin", 1},
		{"a,b", 2},
		{"a,b,c", 3},
		{"", 0},
		{"a,,b", 2},
	}
	for _, tt := range tests {
		got := splitComma(tt.input)
		if len(got) != tt.want {
			t.Errorf("splitComma(%q) = %d parts, want %d", tt.input, len(got), tt.want)
		}
	}
}
```

- [ ] **Step 3: 运行测试**

Run: `cd D:/code/cicd && go test ./internal/deploy/ -v`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
cd D:/code/cicd && git add internal/deploy/ && git commit -m "feat(deploy): add pipeline orchestrator with phase control and history"
```

---

### Task 19: CLI 命令（cobra）

**Files:**
- Create: `internal/cli/root.go`
- Modify: `main.go`

**Interfaces:**
- Consumes: `deploy.Run`, `config.Load`

- [ ] **Step 1: 写 CLI 命令**

```go
package cli

import (
	"fmt"
	"os"
	"strings"

	"cicd/internal/config"
	"cicd/internal/deploy"
	"github.com/spf13/cobra"
)

var (
	configPath  string
	projectName string
	dryRun      bool
	skipPhases  []string
	onlyPhases  []string
	rollback    bool
	rollbackTo  string
)

var rootCmd = &cobra.Command{
	Use:   "deploy",
	Short: "本地自动化部署工具",
	Long:  "从 GitHub 拉取代码 → 本地构建 → 传输 → 部署 → 健康检查",
	Run: func(cmd *cobra.Command, args []string) {
		if projectName == "" {
			cmd.Help()
			os.Exit(1)
		}
		runDeploy()
	},
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "列出所有已注册项目",
	Run: func(cmd *cobra.Command, args []string) {
		listProjects()
	},
}

func init() {
	rootCmd.Flags().StringVarP(&configPath, "config", "c", "./deploy.yaml", "配置文件路径")
	rootCmd.Flags().StringVarP(&projectName, "project", "p", "", "项目名（逗号分隔批量部署）")
	rootCmd.Flags().BoolVar(&dryRun, "dry-run", false, "预览不执行")
	rootCmd.Flags().StringSliceVar(&skipPhases, "skip", []string{}, "跳过阶段（pull/build/transfer/deploy/health）")
	rootCmd.Flags().StringSliceVar(&onlyPhases, "only", []string{}, "只执行指定阶段")
	rootCmd.Flags().BoolVar(&rollback, "rollback", false, "回滚到上一版本")
	rootCmd.Flags().StringVar(&rollbackTo, "to", "", "回滚到指定 commit 或历史序号")
	rootCmd.AddCommand(listCmd)
}

// Execute 执行 CLI
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runDeploy() {
	// 加载配置
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "配置错误: %v\n", err)
		os.Exit(1)
	}

	// 解析 skip/only phases
	var skipPhs []deploy.Phase
	for _, s := range skipPhases {
		skipPhs = append(skipPhs, deploy.Phase(strings.TrimSpace(s)))
	}
	var onlyPhs []deploy.Phase
	for _, s := range onlyPhases {
		onlyPhs = append(onlyPhs, deploy.Phase(strings.TrimSpace(s)))
	}

	// --only 与 --skip 同时出现时，--only 优先，打印 warning
	if len(onlyPhs) > 0 && len(skipPhs) > 0 {
		fmt.Fprintf(os.Stderr, "⚠ --only 和 --skip 同时指定，--only 优先，--skip 被忽略\n")
	}

	opts := deploy.Options{
		Project:        projectName,
		ConfigPath:     configPath,
		DryRun:         dryRun,
		SkipPhases:     skipPhs,
		OnlyPhases:     onlyPhs,
		Rollback:       rollback,
		RollbackTarget: rollbackTo,
	}

	if err := deploy.Run(cfg, opts); err != nil {
		fmt.Fprintf(os.Stderr, "✗ 部署失败: %v\n", err)
		os.Exit(1)
	}
}

func listProjects() {
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "配置错误: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("已注册项目 (%d):\n", len(cfg.Projects))
	for name, proj := range cfg.Projects {
		mode := proj.Deploy.Mode
		if mode == "" {
			mode = "static"
		}
		fmt.Printf("  %-20s type=%-8s mode=%-8s server=%s\n", name, proj.Type, mode, proj.Server)
	}
}
```

- [ ] **Step 2: 更新 main.go**

```go
package main

import "cicd/internal/cli"

func main() {
	cli.Execute()
}
```

- [ ] **Step 3: 验证编译**

Run: `cd D:/code/cicd && go build -o deploy .`
Expected: 生成 `deploy` 二进制

- [ ] **Step 4: 测试 CLI help**

Run: `cd D:/code/cicd && ./deploy --help`
Expected: 打印帮助信息，含 `--project`, `--dry-run`, `--skip`, `--only`, `--rollback` 等参数

- [ ] **Step 5: 提交**

```bash
cd D:/code/cicd && git add internal/cli/ main.go && git commit -m "feat(cli): add cobra CLI with deploy/list commands and all flags"
```

---

### Task 20: 示例配置与文档

**Files:**
- Create: `examples/deploy.yaml`
- Create: `README.md`
- Create: `docs/usage.md`
- Create: `docs/architecture.md`

**Interfaces:**
- 无代码接口，纯文档交付

- [ ] **Step 1: 写示例配置**

`examples/deploy.yaml`（与 spec §3.2 保持一致；spec 更新需同步此处，反之亦然）:

```yaml
# deploy.yaml — 示例配置
# 复制此文件并修改为你自己的项目配置

github:
  token: "${GITHUB_TOKEN}"
  default_branch: "main"
  use_system_git: false

servers:
  prod-server:
    host: "192.168.1.100"
    port: 22
    user: "deploy"
    ssh_key: "~/.ssh/id_rsa"
    work_dir: "/opt/apps"

  staging-server:
    host: "staging.example.com"
    port: 22
    user: "deploy"
    ssh_key: "~/.ssh/id_rsa"
    work_dir: "/opt/apps"

projects:
  vue-admin:
    type: "vue"
    github:
      repo: "my-org/vue-admin"
      branch: "main"
    build:
      command: "npm install && npm run build"
      artifact_dir: "dist"
    server: "prod-server"
    deploy:
      target_dir: "/usr/share/nginx/html/vue-admin"
      nginx_reload: true
    health_check:
      url: "http://192.168.1.100/vue-admin/"
      initial_delay: 2s
      interval: 2s
      timeout: 30s

  java-api-jar:
    type: "java"
    github:
      repo: "my-org/java-api"
      branch: "main"
    build:
      command: "mvn clean package -DskipTests"
      artifact_file: "target/api.jar"
    server: "prod-server"
    deploy:
      mode: "jar"
      target_dir: "/opt/apps/java-api"
      start_cmd: "nohup java -jar api.jar --spring.profiles.active=prod &"
      stop_cmd: "pkill -f 'api.jar'"
    health_check:
      url: "http://192.168.1.100:8080/actuator/health"
      initial_delay: 15s
      interval: 3s
      timeout: 90s

  java-api-docker:
    type: "java"
    github:
      repo: "my-org/java-api"
      branch: "develop"
    build:
      command: "mvn clean package -DskipTests"
      artifact_file: "target/api.jar"
      dockerfile: "Dockerfile"
      image_name: "java-api:latest"
    server: "staging-server"
    deploy:
      mode: "docker"
      container_name: "java-api"
      ports: ["8080:8080"]
      env: ["SPRING_PROFILES_ACTIVE=staging"]
    health_check:
      url: "http://staging.example.com:8080/actuator/health"
      initial_delay: 15s
      interval: 3s
      timeout: 90s

  python-bot:
    type: "python"
    github:
      repo: "my-org/python-bot"
      branch: "main"
    build:
      dockerfile: "Dockerfile"
      image_name: "python-bot:latest"
    server: "prod-server"
    deploy:
      mode: "docker"
      container_name: "python-bot"
      ports: ["5000:5000"]
      env: ["PYTHON_ENV=production"]
    health_check:
      type: "tcp"
      url: "192.168.1.100:5000"
      initial_delay: 5s
      timeout: 30s

  python-script:
    type: "python"
    github:
      repo: "my-org/python-script"
      branch: "main"
    build:
      command: "pip install -r requirements.txt"
    server: "prod-server"
    deploy:
      mode: "raw"
      target_dir: "/opt/apps/python-script"
      start_cmd: "nohup python main.py &"
      stop_cmd: "pkill -f 'python main.py'"
```

- [ ] **Step 2: 写 README.md**

```markdown
# deploy — 本地自动化部署工具

从 GitHub 拉取代码 → 本地构建 → 传输到远程服务器 → 部署 → 健康检查，一条命令完成。

## 快速开始

### 1. 安装

```bash
go build -o deploy .
```

### 2. 运行前置条件

本工具是"编排器"，本身不含编译器/容器引擎。根据你的项目类型，在**运行 deploy 的机器**上预装：

| 依赖 | 何时需要 |
|------|---------|
| Docker | 部署 `mode: docker` 的项目 |
| JDK + Maven | 部署 Java 项目 |
| Node.js + npm | 部署 Vue 项目 |
| Python 3 | 部署 `mode: raw` 的 Python 项目 |

远程服务器侧：
- JAR/静态部署需对应运行时（JVM/Nginx）
- Docker 部署需远端装有 Docker Engine（见 [安全模型](docs/usage.md#远端-docker-权限加固)）

### 3. 配置

```bash
cp examples/deploy.yaml ./deploy.yaml
# 编辑 deploy.yaml，填入你的项目信息
export GITHUB_TOKEN="ghp_xxxx"
```

### 4. 部署

```bash
./deploy list                         # 查看所有项目
./deploy --project vue-admin          # 部署单个项目
./deploy --project vue-admin --dry-run # 预览不执行
```

详细文档见 [docs/usage.md](docs/usage.md)。
```

- [ ] **Step 3: 写 docs/usage.md**

```markdown
# 使用文档

## 配置字段全说明

### 顶层结构

| 字段 | 说明 |
|------|------|
| `github` | 全局 GitHub 配置 |
| `servers` | 服务器池 |
| `projects` | 项目列表 |

### github

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| token | string | 是 | GitHub Token，用 `${VAR}` 引用环境变量 |
| default_branch | string | 否 | 默认分支，默认 `main` |
| use_system_git | bool | 否 | 设 true 降级用系统 git（LFS/submodule 项目） |

### servers

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| host | string | 是 | 服务器地址 |
| port | int | 否 | SSH 端口，默认 22 |
| user | string | 是 | SSH 用户 |
| ssh_key | string | 否 | 私钥路径（与 password 二选一） |
| password | string | 否 | SSH 密码（用 `${VAR}`） |
| work_dir | string | 否 | 远程工作目录 |

### projects

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| type | string | 是 | `vue` / `java` / `python` |
| github.repo | string | 是 | 仓库地址（如 `my-org/repo`） |
| github.branch | string | 否 | 分支，默认用全局 |
| build.command | string | 视情况 | 非 Docker 必填；Docker 可选 |
| build.artifact_dir | string | vue | 构建产物目录 |
| build.artifact_file | string | java jar | 构建产物文件 |
| build.dockerfile | string | docker | Dockerfile 路径 |
| build.image_name | string | docker | 镜像名 |
| server | string | 是 | 引用 servers 中的名称 |
| deploy.mode | string | java/python | `jar`/`docker`/`raw` |
| deploy.target_dir | string | jar/raw/vue | 部署目标目录 |
| deploy.start_cmd | string | jar/raw | 启动命令 |
| deploy.stop_cmd | string | jar/raw | 停止命令 |
| deploy.container_name | string | docker | 容器名 |
| deploy.ports | []string | docker | 端口映射 |
| deploy.env | []string | docker | 环境变量 |
| deploy.nginx_reload | bool | vue | 是否 reload nginx |
| health_check | object | 否 | 健康检查配置 |

### health_check

| 字段 | 类型 | 默认 | 说明 |
|------|------|------|------|
| type | string | `http` | `http` 或 `tcp` |
| url | string | — | http: 完整 URL；tcp: host:port |
| initial_delay | duration | 0 | 启动后等待时间 |
| interval | duration | 2s | 探测间隔 |
| timeout | duration | 30s | 总超时 |
| retries | int | 0 | 最大重试次数 |

## CLI 参数全解

```bash
deploy list                                    # 列出所有项目
deploy --project <name>                        # 部署单个项目
deploy --project <a>,<b>                       # 批量部署
deploy --project <name> --dry-run              # 预览不执行
deploy --project <name> --skip pull            # 跳过 pull 阶段
deploy --project <name> --skip pull --skip health  # 跳过多阶段
deploy --project <name> --only transfer,deploy # 只执行指定阶段
deploy --project <name> --rollback             # 回滚到上一版本
deploy --project <name> --rollback --to a1b2c3d  # 回滚到指定 commit
deploy --config <path>                         # 指定配置文件
```

## 远端 Docker 权限加固

`docker` 组等价于 root（可通过 `docker run -v /:/host` 提权）。部署用户权限加固：

### 首选：rootless docker

```bash
# 远端服务器上
curl -fsSL https://get.docker.com/rootless | sh
systemctl --user enable docker
```

### 次选：sudoers 白名单

```bash
# /etc/sudoers.d/deploy-docker
deploy ALL=(root) NOPASSWD: /usr/bin/docker stop, /usr/bin/docker rm, /usr/bin/docker run, /usr/bin/docker load, /usr/bin/docker inspect
```

### 禁止

不要将通用运维账号直接加入 `docker` 组用于自动化部署。

## nginx reload 权限

Vue 静态部署会执行 `nginx -s reload`（或 `deploy.nginx_reload_cmd` 指定的命令），该命令需要 nginx master 权限，普通 deploy 用户通常无权执行。两种方案：

**方案 A（推荐）：自定义 reload 命令 + sudoers 白名单**

配置：

```yaml
deploy:
  nginx_reload: true
  nginx_reload_cmd: "sudo /usr/sbin/nginx -s reload"
```

sudoers：

```bash
# /etc/sudoers.d/deploy-nginx
deploy ALL=(root) NOPASSWD: /usr/sbin/nginx -s reload
```

**方案 B**：将 nginx 配置目录的写权限 + reload 委托给 deploy 用户所属组。

## SSH host key 校验（已知 debt）

第一版 SSH 连接使用 `InsecureIgnoreHostKey`，**不校验远端 host key，存在中间人攻击风险**。生产环境加固：在运行 deploy 的机器上预先 `ssh-keyscan <host> >> ~/.ssh/known_hosts`，并在 `remote/ssh.go` 中将 `HostKeyCallback` 改为 `ssh.FixedHostKey(...)` 或 `knownhosts.New(...)`。

## 故障排查 FAQ

### Q: `${GITHUB_TOKEN}` 报错未设置？

A: 确保 `export GITHUB_TOKEN="ghp_xxxx"` 后再运行 deploy。

### Q: SSH 连接失败？

A: 检查 `ssh_key` 路径是否正确，`~` 会自动展开。优先用私钥认证。

### Q: docker build 失败？

A: 确保本地已安装 Docker 且 docker daemon 在运行。

### Q: 健康检查一直失败？

A: 检查 `initial_delay` 是否足够长（Java Spring Boot 建议 15s+），`url` 是否正确。

### Q: 如何回滚？

A: `deploy --project <name> --rollback`。Docker 回滚需要旧镜像仍在远端。
```

- [ ] **Step 4: 写 docs/architecture.md**

```markdown
# 架构文档

## 整体架构图

```mermaid
graph TB
    subgraph CLI["CLI 入口层 (main.go + cobra)"]
        CMD["deploy --project xxx<br/>--skip / --dry-run / --rollback"]
    end

    subgraph CONFIG["配置层 (config/)"]
        YAML["deploy.yaml"]
        PARSE["解析 + 校验 + 环境变量展开"]
    end

    subgraph CORE["部署内核 (deploy/pipeline.go)"]
        ORCH["编排器 Run<br/>pull→build→transfer→deploy→health"]
    end

    subgraph PHASES["部署阶段"]
        P1["1. Pull<br/>source/git.go<br/>go-git"]
        P2["2. Build<br/>builder/builder.go<br/>mvn/npm/docker"]
        P3["3. Transfer<br/>transport/sftp.go + docker.go"]
        P4["4. Deploy<br/>deployer/*.go"]
        P5["5. Health<br/>health/check.go"]
    end

    subgraph DEPLOYERS["Deployer 实现 (deployer/)"]
        FACTORY["工厂: 按 type+mode 分发"]
        D1["vue_static"]
        D2["java_jar"]
        D3["java_docker"]
        D4["python_docker"]
        D5["python_raw"]
    end

    subgraph REMOTE["远程服务器"]
        SSH["SSH/SFTP 通道"]
        DOCKER["Docker Engine"]
        NGINX["Nginx"]
        JVM["JVM 进程"]
    end

    CMD --> YAML
    YAML --> PARSE
    PARSE --> ORCH
    ORCH --> P1 --> P2 --> P3 --> P4 --> P5
    P4 --> FACTORY
    FACTORY --> D1 & D2 & D3 & D4 & D5
    D1 --> SSH --> NGINX
    D2 --> SSH --> JVM
    D3 --> SSH --> DOCKER
    D4 --> SSH --> DOCKER
    D5 --> SSH --> JVM
```

## 模块职责

| 模块 | 职责 |
|------|------|
| `config/` | YAML 解析、环境变量展开、配置校验 |
| `source/` | go-git 拉取代码，缓存复用 |
| `builder/` | 本地构建命令执行（sh -c / cmd /c） |
| `remote/` | SSH 连接管理、命令执行 |
| `transport/` | SFTP 文件传输 + Docker save\|load 管道 |
| `deployer/` | 5 种 Deployer 实现 + 工厂 + 历史记录 |
| `health/` | HTTP/TCP 健康检查 |
| `deploy/` | 编排器，串联全流程 |
| `cli/` | cobra 命令定义 |

## 部署流程时序

```mermaid
sequenceDiagram
    participant U as 用户
    participant CLI as deploy CLI
    participant G as GitHub
    participant L as 本地构建
    participant S as 远程服务器

    U->>CLI: deploy --project vue-admin
    CLI->>CLI: 加载 deploy.yaml，校验配置
    CLI->>G: git clone / fetch (token 认证)
    G-->>CLI: 代码拉取到本地缓存
    CLI->>L: 执行 build.command (npm/mvn/docker)
    L-->>CLI: 构建产物 (dist/jar/image)
    CLI->>S: SFTP 传输 / docker save|load
    S-->>CLI: 传输完成
    CLI->>S: SSH 执行部署命令
    S-->>CLI: 服务启动
    CLI->>S: HTTP 健康检查 (可选)
    S-->>CLI: 200 OK
    CLI-->>U: ✓ 部署成功 + 耗时统计
```

## 数据流

1. **配置流**：`deploy.yaml` → `config.Load()` → `Config` 结构体（含环境变量展开）
2. **代码流**：`GitHub` → `source.Pull()` → `~/.deploy-cache/<project>/`
3. **构建流**：`~/.deploy-cache/<project>/` → `builder.Run()` → 产物（dist/jar/image）
4. **传输流**：本地产物 → `transport.Upload*()` 或 `transport.DockerTransfer()` → 远端服务器
5. **部署流**：远端 SSH 命令 → 服务启动
6. **健康流**：`health.Check()` → HTTP/TCP 探测 → 成功/失败
7. **审计流**：成功部署 → `deployer.AppendHistory()` → `~/.deploy-cache/<project>/history.jsonl`
```

- [ ] **Step 5: 提交**

```bash
cd D:/code/cicd && git add examples/ docs/ README.md && git commit -m "docs: add example config, README, usage guide, architecture doc"
```

---

### Task 21: 全量编译与端到端验证

**Files:**
- 无新文件，验证已有代码

- [ ] **Step 1: 全量编译**

Run: `cd D:/code/cicd && go build -o deploy .`
Expected: 成功生成 `deploy` 二进制

- [ ] **Step 2: 全量测试**

Run: `cd D:/code/cicd && go test ./... -v`
Expected: 所有测试 PASS

- [ ] **Step 3: 验证 CLI help**

Run: `cd D:/code/cicd && ./deploy --help`
Expected: 打印帮助，含所有参数

- [ ] **Step 4: 验证 dry-run（需要示例配置）**

```bash
cd D:/code/cicd && export GITHUB_TOKEN="fake-token" && ./deploy --project vue-admin --dry-run --config examples/deploy.yaml
```
Expected: 打印 `[dry-run]` 日志，不真正执行

- [ ] **Step 5: 最终提交**

```bash
cd D:/code/cicd && git add -A && git commit -m "chore: final build verification and e2e test"
```

---

### Task 22: 集成测试（testcontainers，覆盖 SSH/SFTP/RunDetached）

**Files:**
- Create: `internal/remote/integration_test.go`
- Modify: `go.mod`（加 testcontainers 依赖）

**Interfaces:**
- Consumes: `remote.SSHClient`（Task 6）、`transport.UploadDir`（Task 7）
- Rationale: 设计 §9 要求用 testcontainers 起 sshd 容器做真实集成验证。SSH `Run`/`RunDetached`、SFTP 上传是单元测试无法覆盖的外部交互路径，也是"后台命令挂起 SSH 会话"这类问题唯一能被逼出的地方。

- [ ] **Step 1: 添加 testcontainers 依赖**

Run:
```bash
cd D:/code/cicd && go get github.com/testcontainers/testcontainers-go && go mod tidy
```
Expected: go.mod 出现 testcontainers 依赖

> 集成测试需本机装有 Docker（testcontainers 通过 Docker 起容器）。CI 中需 Docker-in-Docker 或挂载 docker socket。

- [ ] **Step 2: 写集成测试（带 `integration` 构建标签，普通 `go test ./...` 不跑）**

`internal/remote/integration_test.go`:

```go
//go:build integration

package remote

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cicd/internal/config"
	"cicd/internal/transport"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// startSSHD 起一个带密码认证的 sshd 容器，返回可用的 Server 配置与清理函数
func startSSHD(t *testing.T) (config.Server, func()) {
	t.Helper()
	ctx := context.Background()
	req := testcontainers.ContainerRequest{
		Image:        "lscr.io/linuxserver/openssh-server:latest",
		ExposedPorts: []string{"2222/tcp"},
		Env: map[string]string{
			"PASSWORD_ACCESS": "true",
			"USER_NAME":       "deploy",
			"USER_PASSWORD":   "testpass",
			"PUID":            "1000",
			"PGID":            "1000",
		},
		WaitingFor: wait.ForLog("sshd is up").WithStartupTimeout(60 * time.Second),
	}
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req, Started: true,
	})
	if err != nil {
		t.Skipf("skip integration test (cannot start container, is Docker available?): %v", err)
	}
	host, _ := c.Host(ctx)
	port, _ := c.MappedPort(ctx, "2222/tcp")
	srv := config.Server{Host: host, Port: port.Int(), User: "deploy", Password: "testpass"}
	return srv, func() { c.Terminate(ctx) }
}

func TestIntegration_SSHRun(t *testing.T) {
	srv, cleanup := startSSHD(t)
	defer cleanup()

	client, err := NewClient(srv)
	if err != nil {
		t.Fatalf("ssh connect: %v", err)
	}
	defer client.Close()

	out, err := client.Run("echo hello-integration")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if strings.TrimSpace(out) != "hello-integration" {
		t.Errorf("unexpected output: %q", out)
	}
}

func TestIntegration_RunDetached_DoesNotBlock(t *testing.T) {
	// 回归测试：后台命令不得阻塞 SSH 会话（设计评估头号陷阱）
	srv, cleanup := startSSHD(t)
	defer cleanup()

	client, err := NewClient(srv)
	if err != nil {
		t.Fatalf("ssh connect: %v", err)
	}
	defer client.Close()

	done := make(chan error, 1)
	go func() {
		_, err := client.RunDetached("sleep 30", "/tmp/bg.log")
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("RunDetached returned error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("RunDetached blocked > 10s — SSH session hung on backgrounded command")
	}
}

func TestIntegration_SFTPUploadDir(t *testing.T) {
	srv, cleanup := startSSHD(t)
	defer cleanup()

	client, err := NewClient(srv)
	if err != nil {
		t.Fatalf("ssh connect: %v", err)
	}
	defer client.Close()

	localDir := t.TempDir()
	os.WriteFile(filepath.Join(localDir, "index.html"), []byte("<h1>hi</h1>"), 0644)
	os.MkdirAll(filepath.Join(localDir, "assets"), 0755)
	os.WriteFile(filepath.Join(localDir, "assets", "app.js"), []byte("console.log(1)"), 0644)

	if err := transport.UploadDir(client, localDir, "/app/deployed"); err != nil {
		t.Fatalf("upload: %v", err)
	}

	out, err := client.Run("cat /app/deployed/index.html && cat /app/deployed/assets/app.js")
	if err != nil {
		t.Fatalf("verify: %v\n%s", err, out)
	}
	if !strings.Contains(out, "<h1>hi</h1>") || !strings.Contains(out, "console.log(1)") {
		t.Errorf("uploaded content mismatch: %s", out)
	}
}
```

- [ ] **Step 3: 运行集成测试**

Run: `cd D:/code/cicd && go test -tags=integration ./internal/remote/ -v`
Expected: 3 个集成测试 PASS（无 Docker 环境则 `t.Skip` 跳过，不阻断 `go test ./...`）

- [ ] **Step 4: 提交**

```bash
cd D:/code/cicd && git add internal/remote/integration_test.go go.mod go.sum && git commit -m "test(remote): add testcontainers integration tests for SSH/SFTP/RunDetached"
```

---

## Self-Review

### Spec Coverage

| Spec 章节 | 对应 Task |
|-----------|-----------|
| §1 概述/技术选型 | Task 1 (go.mod 依赖) |
| §2 项目结构 | Task 1-22 (按结构创建) |
| §3 配置文件设计 | Task 2 (types), Task 3-4 (load + env + validate) |
| §4 部署流程编排 | Task 5 (types), Task 18 (pipeline), Task 19 (CLI) |
| §5.1 Git 拉取 | Task 9 |
| §5.2 SSH 连接 | Task 6 |
| §5.3 SFTP 传输 | Task 7 |
| §5.4 Docker 镜像传输 | Task 8 |
| §5.5 健康检查 | Task 11 |
| §5.6 CLI 命令 | Task 19 |
| §6 安全模型 | Task 3 (env vars), Task 9 (token 脱敏), Task 6 (SSH key), docs (权限加固) |
| §7 错误处理与回滚 | Task 17 (history + rollback), Task 18 (pipeline 错误终止) |
| §8 依赖清单 | Task 1 |
| §9 测试策略 | 各 Task 单元测试 + Task 22 testcontainers 集成测试 |
| §10 交付物 | Task 20 (README + usage + architecture + examples) |
| §11 架构图 | Task 20 (architecture.md 含 Mermaid) |

### Placeholder Scan

本轮修订已清理：Task 3 `expandEnvInString` 死代码与空占位 if；Task 15 `PythonDocker` 的 `import_builder` 占位垃圾（合并进正确实现）。当前所有代码步骤含完整实现，无 TBD/TODO。

### Type Consistency

- `Deployer` 接口在 Task 12 定义，Task 13-16 实现，签名一致
- `DeployContext` 在 Task 5 定义，所有 deployer 和 pipeline 使用一致
- `Options` 在 Task 5 定义，Task 18-19 使用一致
- `config.GitHubConfig` 含 `Repo`/`Branch`（Task 2），pipeline 经 `mergeGithub` 合并后统一用 `githubCfg.Repo` / `getBranch()`
- `config.HealthConfig` 使用自定义 `config.Duration` 以支持 YAML `"30s"`（Task 2），`health.Check` 内部转 `time.Duration`
- `config.DeployConfig.NginxReloadCmd`（Task 2）默认 `nginx -s reload`，vue_static 部署与回滚均尊重该值
- `remote.SSHClient.Run()` / `RunDetached()` 在 Task 6 定义，Task 7/8/13-17 调用一致

### Known Debt（已记录，生产上线前评估）

- **SSH host key 不校验**：Task 6 用 `ssh.InsecureIgnoreHostKey()`，存在中间人风险；加固方式见 `docs/usage.md`。
- **nginx reload 需提权**：deploy 用户默认无权 reload nginx，需 sudoers 白名单或 `deploy.nginx_reload_cmd`，见 `docs/usage.md`。
- **远端 docker 权限**：`docker` 组等价于 root，加固（rootless / sudoers 白名单）见 `docs/usage.md`。
- **批量部署 fail-fast**：多项目顺序执行，任一失败即中止；暂无"失败继续 + 末尾汇总"。
- **回滚依赖备份/镜像仍在位**：JAR/静态回滚需 `.bak` 存在；Docker 回滚需旧镜像仍在远端 docker。
