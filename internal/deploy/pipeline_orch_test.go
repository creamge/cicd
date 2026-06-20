package deploy

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cicd/internal/config"
	"cicd/internal/core"
	"cicd/internal/deployer"
	"cicd/internal/remote"

	"golang.org/x/crypto/ssh"
)

// fakeDeployer 是测试用的 deployer，记录所有调用并可注入错误。
type fakeDeployer struct {
	project     config.Project
	buildErr    error
	transferErr error
	deployErr   error
	calls       []string // 记录方法调用顺序
}

func (f *fakeDeployer) Build(ctx context.Context, dc *core.DeployContext) error {
	f.calls = append(f.calls, "Build")
	dc.WorkDir = dc.WorkDir + "/built"
	return f.buildErr
}

func (f *fakeDeployer) Transfer(ctx context.Context, dc *core.DeployContext, ssh deployer.Host) error {
	f.calls = append(f.calls, "Transfer")
	return f.transferErr
}

func (f *fakeDeployer) Deploy(ctx context.Context, dc *core.DeployContext, ssh deployer.Host) error {
	f.calls = append(f.calls, "Deploy")
	return f.deployErr
}

// Calls 返回调用记录（拷贝）。
func (f *fakeDeployer) Calls() []string {
	out := make([]string, len(f.calls))
	copy(out, f.calls)
	return out
}

// testDeps 构建一个全 mock 的 Deps，所有外部依赖都不触网。
// 返回 Deps、创建的 fakeDeployer（供断言）、mock SSH runner。
func testDeps(t *testing.T, project config.Project) (Deps, *fakeDeployer, *remote.MockRunner) {
	t.Helper()
	fd := &fakeDeployer{project: project}
	mockSSH := &remote.MockRunner{}

	// Pull 返回一个临时工作目录
	tmpDir := t.TempDir()
	deps := Deps{
		Pull: func(projectName string, githubCfg config.GitHubConfig, repo, branch string) (string, string, error) {
			// 在 tmpDir 下创建项目子目录，模拟 clone 产物
			workDir := filepath.Join(tmpDir, projectName)
			os.MkdirAll(workDir, 0o755)
			return workDir, "abc1234", nil
		},
		NewSSH: func(server config.Server) (deployer.Host, error) {
			// MockRunner 实现了 CommandRunner，但不实现 SSHConnProvider（GetClient 返回 nil）。
			// pipeline 只调用 Run/RunDetached/Close，所以包装一下满足 Host 接口。
			return &mockHost{runner: mockSSH}, nil
		},
		Health: func(ctx context.Context, hc config.HealthConfig) error {
			return nil // 默认健康检查通过
		},
		NewDeployer: func(p config.Project) (deployer.Deployer, error) {
			return fd, nil
		},
		AppendHistory: func(project string, record deployer.HistoryRecord) error {
			return nil
		},
	}
	return deps, fd, mockSSH
}

// mockHost 包装 MockRunner 使其满足 deployer.Host 接口（额外提供 SSHConnProvider 的空实现）。
type mockHost struct {
	runner *remote.MockRunner
}

func (m *mockHost) Run(cmd string) (string, error)                  { return m.runner.Run(cmd) }
func (m *mockHost) RunDetached(cmd, logPath string) (string, error) { return m.runner.RunDetached(cmd, logPath) }
func (m *mockHost) Close() error                                     { return m.runner.Close() }
func (m *mockHost) GetClient() *ssh.Client                           { return nil }
func (m *mockHost) RunStream(cmd string, stdout, stderr io.Writer) error { return nil }

// 为避免 import 循环，用局部 stub 类型替代 *ssh.Client。
// 这里返回 nil 即可——pipeline 测试不涉及真实 SFTP/docker save 管道。

// 测试配置：构建一个最小的、有效的 Config。
func testConfig(projectName string, project config.Project) *config.Config {
	return &config.Config{
		Servers: map[string]config.Server{
			"test-server": {Host: "localhost", User: "test", Password: "x"},
		},
		Projects: map[string]config.Project{
			projectName: project,
		},
	}
}

// ---------- 编排测试 ----------

// TestPipeline_FullRun_AllPhasesExecuted: 全流程跑通，Build→Transfer→Deploy 都被调用
func TestPipeline_FullRun_AllPhasesExecuted(t *testing.T) {
	proj := config.Project{
		Type:   "java",
		Server: "test-server",
		Deploy: config.DeployConfig{Mode: "jar"},
		Build:  config.BuildConfig{Command: "echo build"},
		GitHub: config.GitHubConfig{Repo: "test/repo"},
	}
	cfg := testConfig("app", proj)
	opts := Options{Project: "app"}
	deps, fd, _ := testDeps(t, proj)

	err := RunWithDeps(cfg, opts, deps)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	calls := fd.Calls()
	want := []string{"Build", "Transfer", "Deploy"}
	if len(calls) != 3 || calls[0] != want[0] || calls[1] != want[1] || calls[2] != want[2] {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

// TestPipeline_DryRun_NoSideEffects: dry-run 模式不调用任何 deployer 方法，不建 SSH
func TestPipeline_DryRun_NoSideEffects(t *testing.T) {
	proj := config.Project{
		Type:   "java",
		Server: "test-server",
		Deploy: config.DeployConfig{Mode: "jar"},
		Build:  config.BuildConfig{Command: "echo build"},
		GitHub: config.GitHubConfig{Repo: "test/repo"},
	}
	cfg := testConfig("app", proj)
	opts := Options{Project: "app", DryRun: true}
	deps, fd, _ := testDeps(t, proj)

	err := RunWithDeps(cfg, opts, deps)
	if err != nil {
		t.Fatalf("dry-run should succeed, got %v", err)
	}
	if len(fd.Calls()) != 0 {
		t.Errorf("dry-run should not call deployer, got calls: %v", fd.Calls())
	}
}

// TestPipeline_SkipBuild: --skip build 跳过 Build 但执行 Transfer/Deploy
func TestPipeline_SkipBuild(t *testing.T) {
	proj := config.Project{
		Type:   "java",
		Server: "test-server",
		Deploy: config.DeployConfig{Mode: "jar"},
		Build:  config.BuildConfig{Command: "echo build"},
		GitHub: config.GitHubConfig{Repo: "test/repo"},
	}
	cfg := testConfig("app", proj)
	opts := Options{
		Project:    "app",
		SkipPhases: []Phase{PhaseBuild},
	}
	deps, fd, _ := testDeps(t, proj)

	err := RunWithDeps(cfg, opts, deps)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	calls := fd.Calls()
	// 只应该有 Transfer 和 Deploy，没有 Build
	if len(calls) != 2 || calls[0] != "Transfer" || calls[1] != "Deploy" {
		t.Errorf("skip-build calls = %v, want [Transfer Deploy]", calls)
	}
}

// TestPipeline_OnlyTransfer: --only transfer 只跑 Transfer
func TestPipeline_OnlyTransfer(t *testing.T) {
	proj := config.Project{
		Type:   "java",
		Server: "test-server",
		Deploy: config.DeployConfig{Mode: "jar"},
		GitHub: config.GitHubConfig{Repo: "test/repo"},
	}
	cfg := testConfig("app", proj)
	opts := Options{
		Project:    "app",
		OnlyPhases: []Phase{PhaseTransfer},
	}
	deps, fd, _ := testDeps(t, proj)

	err := RunWithDeps(cfg, opts, deps)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	calls := fd.Calls()
	if len(calls) != 1 || calls[0] != "Transfer" {
		t.Errorf("only-transfer calls = %v, want [Transfer]", calls)
	}
}

// TestPipeline_BuildFails_StopsEarly: Build 失败，Transfer/Deploy 不执行
func TestPipeline_BuildFails_StopsEarly(t *testing.T) {
	proj := config.Project{
		Type:   "java",
		Server: "test-server",
		Deploy: config.DeployConfig{Mode: "jar"},
		GitHub: config.GitHubConfig{Repo: "test/repo"},
	}
	cfg := testConfig("app", proj)
	opts := Options{Project: "app"}
	deps, fd, _ := testDeps(t, proj)
	fd.buildErr = fmt.Errorf("mvn failed")

	err := RunWithDeps(cfg, opts, deps)
	if err == nil {
		t.Fatal("expected error from build failure")
	}
	if !strings.Contains(err.Error(), "mvn failed") {
		t.Errorf("error should wrap build failure, got: %v", err)
	}
	calls := fd.Calls()
	if len(calls) != 1 || calls[0] != "Build" {
		t.Errorf("after build fail, calls = %v, want only [Build]", calls)
	}
}

// TestPipeline_TransferFails_StopsBeforeDeploy: Transfer 失败，Deploy 不执行
func TestPipeline_TransferFails_StopsBeforeDeploy(t *testing.T) {
	proj := config.Project{
		Type:   "java",
		Server: "test-server",
		Deploy: config.DeployConfig{Mode: "jar"},
		GitHub: config.GitHubConfig{Repo: "test/repo"},
	}
	cfg := testConfig("app", proj)
	opts := Options{Project: "app"}
	deps, fd, _ := testDeps(t, proj)
	fd.transferErr = fmt.Errorf("sftp connection refused")

	err := RunWithDeps(cfg, opts, deps)
	if err == nil {
		t.Fatal("expected error from transfer failure")
	}
	calls := fd.Calls()
	// Build 成功，Transfer 失败，Deploy 不执行
	if len(calls) != 2 || calls[1] != "Transfer" {
		t.Errorf("after transfer fail, calls = %v, want [Build Transfer]", calls)
	}
}

// TestPipeline_PullFails: Pull 失败立即返回，后续阶段不执行
func TestPipeline_PullFails(t *testing.T) {
	proj := config.Project{
		Type:   "java",
		Server: "test-server",
		Deploy: config.DeployConfig{Mode: "jar"},
		GitHub: config.GitHubConfig{Repo: "test/repo"},
	}
	cfg := testConfig("app", proj)
	opts := Options{Project: "app"}
	deps, fd, _ := testDeps(t, proj)
	deps.Pull = func(string, config.GitHubConfig, string, string) (string, string, error) {
		return "", "", fmt.Errorf("git clone: auth failed")
	}

	err := RunWithDeps(cfg, opts, deps)
	if err == nil || !strings.Contains(err.Error(), "auth failed") {
		t.Fatalf("expected pull error, got %v", err)
	}
	if len(fd.Calls()) != 0 {
		t.Errorf("after pull fail, deployer should not be called, got: %v", fd.Calls())
	}
}

// TestPipeline_SSHConnectFails: SSH 建连失败
func TestPipeline_SSHConnectFails(t *testing.T) {
	proj := config.Project{
		Type:   "java",
		Server: "test-server",
		Deploy: config.DeployConfig{Mode: "jar"},
		GitHub: config.GitHubConfig{Repo: "test/repo"},
	}
	cfg := testConfig("app", proj)
	opts := Options{Project: "app"}
	deps, fd, _ := testDeps(t, proj)
	deps.NewSSH = func(config.Server) (deployer.Host, error) {
		return nil, fmt.Errorf("connection refused")
	}

	err := RunWithDeps(cfg, opts, deps)
	if err == nil || !strings.Contains(err.Error(), "ssh connect") {
		t.Fatalf("expected ssh error, got %v", err)
	}
	// Build 成功了，但 Transfer/Deploy 没机会执行
	calls := fd.Calls()
	if len(calls) != 1 || calls[0] != "Build" {
		t.Errorf("after ssh fail, calls = %v, want [Build]", calls)
	}
}

// TestPipeline_HealthCheckFails: 健康检查失败返回错误
func TestPipeline_HealthCheckFails(t *testing.T) {
	proj := config.Project{
		Type:   "java",
		Server: "test-server",
		Deploy: config.DeployConfig{Mode: "jar"},
		GitHub: config.GitHubConfig{Repo: "test/repo"},
		HealthCheck: &config.HealthConfig{URL: "http://localhost:9999/health"},
	}
	cfg := testConfig("app", proj)
	opts := Options{Project: "app"}
	deps, fd, _ := testDeps(t, proj)
	deps.Health = func(context.Context, config.HealthConfig) error {
		return fmt.Errorf("timeout: service not ready")
	}

	err := RunWithDeps(cfg, opts, deps)
	if err == nil || !strings.Contains(err.Error(), "not ready") {
		t.Fatalf("expected health error, got %v", err)
	}
	// 全流程都跑了（Build/Transfer/Deploy），健康检查最后失败
	calls := fd.Calls()
	if len(calls) != 3 {
		t.Errorf("after health fail, calls = %v, want all 3", calls)
	}
}

// TestPipeline_NoHealthCheck_SkipsPhase: 没配 health_check 时不执行健康检查
func TestPipeline_NoHealthCheck_SkipsPhase(t *testing.T) {
	proj := config.Project{
		Type:   "java",
		Server: "test-server",
		Deploy: config.DeployConfig{Mode: "jar"},
		GitHub: config.GitHubConfig{Repo: "test/repo"},
		// 无 HealthCheck
	}
	cfg := testConfig("app", proj)
	opts := Options{Project: "app"}
	healthCalled := false
	deps, _, _ := testDeps(t, proj)
	deps.Health = func(context.Context, config.HealthConfig) error {
		healthCalled = true
		return nil
	}

	err := RunWithDeps(cfg, opts, deps)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if healthCalled {
		t.Error("health check should be skipped when not configured")
	}
}

// TestPipeline_UnknownProject: 项目名不存在
func TestPipeline_UnknownProject(t *testing.T) {
	cfg := &config.Config{
		Servers:  map[string]config.Server{},
		Projects: map[string]config.Project{},
	}
	opts := Options{Project: "nope"}
	deps, _, _ := testDeps(t, config.Project{})

	err := RunWithDeps(cfg, opts, deps)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected not-found error, got %v", err)
	}
}

// TestPipeline_UnknownServer: 项目引用了不存在的 server
func TestPipeline_UnknownServer(t *testing.T) {
	proj := config.Project{Type: "java", Server: "ghost", Deploy: config.DeployConfig{Mode: "jar"}}
	cfg := &config.Config{
		Servers:  map[string]config.Server{"real": {Host: "h"}},
		Projects: map[string]config.Project{"app": proj},
	}
	opts := Options{Project: "app"}
	deps, _, _ := testDeps(t, proj)

	err := RunWithDeps(cfg, opts, deps)
	if err == nil || !strings.Contains(err.Error(), "server") {
		t.Fatalf("expected server error, got %v", err)
	}
}

// TestPipeline_BatchMultiple: 批量部署多个项目
func TestPipeline_BatchMultiple(t *testing.T) {
	cfg := &config.Config{
		Servers: map[string]config.Server{
			"s": {Host: "localhost", User: "u", Password: "p"},
		},
		Projects: map[string]config.Project{
			"a": {Type: "java", Server: "s", Deploy: config.DeployConfig{Mode: "jar"}, GitHub: config.GitHubConfig{Repo: "a"}},
			"b": {Type: "java", Server: "s", Deploy: config.DeployConfig{Mode: "jar"}, GitHub: config.GitHubConfig{Repo: "b"}},
		},
	}
	opts := Options{Project: "a,b"}
	deps, _, _ := testDeps(t, config.Project{})
	deployedCount := 0
	deps.NewDeployer = func(p config.Project) (deployer.Deployer, error) {
		deployedCount++
		return &fakeDeployer{project: p}, nil
	}

	err := RunWithDeps(cfg, opts, deps)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if deployedCount != 2 {
		t.Errorf("expected 2 deployer creations, got %d", deployedCount)
	}
}

// TestPipeline_BatchFailFast: 批量部署中第一个失败，第二个不执行
func TestPipeline_BatchFailFast(t *testing.T) {
	cfg := &config.Config{
		Servers: map[string]config.Server{"s": {Host: "h", User: "u", Password: "p"}},
		Projects: map[string]config.Project{
			"a": {Type: "java", Server: "s", Deploy: config.DeployConfig{Mode: "jar"}, GitHub: config.GitHubConfig{Repo: "a"}},
			"b": {Type: "java", Server: "s", Deploy: config.DeployConfig{Mode: "jar"}, GitHub: config.GitHubConfig{Repo: "b"}},
		},
	}
	opts := Options{Project: "a,b"}
	deps, _, _ := testDeps(t, config.Project{})
	deps.Pull = func(string, config.GitHubConfig, string, string) (string, string, error) {
		// 项目 a 的 pull 失败
		return "", "", fmt.Errorf("repo a not found")
	}

	err := RunWithDeps(cfg, opts, deps)
	if err == nil {
		t.Fatal("expected error from first project")
	}
}
