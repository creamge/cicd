package deployer

import (
	"context"
	"fmt"
	"io"
	"sync"
	"testing"

	"cicd/internal/config"
	"cicd/internal/core"

	"golang.org/x/crypto/ssh"
)

// testHost 是 deployer 包测试用的 Host 实现（测试内部使用，不导出）。
// 它记录所有 Run/RunDetached 收到的命令，便于断言 deployer 构造的远程命令是否正确。
type testHost struct {
	mu        sync.Mutex
	commands  []string       // 按顺序记录所有命令（Run 和 RunDetached，后者带 "DETACHED:" 前缀）
	responses []responseRule // 有序匹配规则，第一个命中的生效
	closed    bool
}

type responseRule struct {
	substr string
	resp   response
}

type response struct {
	out string
	err error
}

func newTestHost() *testHost {
	return &testHost{}
}

// On 设置匹配子串的返回值（按添加顺序匹配，第一个命中的生效）。
func (h *testHost) On(substr string, out string, err error) *testHost {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.responses = append(h.responses, responseRule{substr: substr, resp: response{out, err}})
	return h
}

func (h *testHost) Run(cmd string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.commands = append(h.commands, cmd)
	for _, rule := range h.responses {
		if containsSub(cmd, rule.substr) {
			return rule.resp.out, rule.resp.err
		}
	}
	return "", nil
}

func (h *testHost) RunDetached(cmd, logPath string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	full := "DETACHED[" + logPath + "]:" + cmd
	h.commands = append(h.commands, full)
	for _, rule := range h.responses {
		if containsSub(cmd, rule.substr) {
			return rule.resp.out, rule.resp.err
		}
	}
	return "", nil
}

func (h *testHost) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	return nil
}

// GetClient 返回 nil（测试不涉及真实 SFTP 通道）。
func (h *testHost) GetClient() *ssh.Client { return nil }

// RunStream 记录命令，返回 nil。
func (h *testHost) RunStream(cmd string, stdout, stderr io.Writer) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.commands = append(h.commands, "STREAM:"+cmd)
	return nil
}

// Commands 返回收到的命令列表（拷贝）。
func (h *testHost) Commands() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, len(h.commands))
	copy(out, h.commands)
	return out
}

func containsSub(s, sub string) bool {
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

// ---------- 各 deployer 的命令构造测试 ----------

// helper: 构造一个带 StepLogger 的 DeployContext（避免 nil panic）
func testDeployContext(projectName string) *core.DeployContext {
	return &core.DeployContext{
		ProjectName: projectName,
		WorkDir:     "/tmp/workdir",
		Artifact:    "/tmp/workdir/app.jar",
		RemoteOS:    "linux",
		Log:         &core.StepLogger{ProjectName: projectName},
	}
}

// JavaJar.Deploy 命令构造（备份在 Transfer 阶段，Deploy 只有 stop + start）
func TestJavaJar_DeployCommands(t *testing.T) {
	proj := config.Project{
		Deploy: config.DeployConfig{
			Mode:     "jar",
			TargetDir: "/opt/app",
			StopCmd:  "pkill -f app.jar",
			StartCmd: "java -jar app.jar",
		},
		Build: config.BuildConfig{ArtifactFile: "target/app.jar"},
	}
	d := &JavaJar{project: proj}
	dc := testDeployContext("app")
	host := newTestHost()

	if err := d.Deploy(context.Background(), dc, host); err != nil {
		t.Fatalf("Deploy failed: %v", err)
	}

	cmds := host.Commands()
	// 期望命令序列：1) stop, 2) detached start
	if len(cmds) != 2 {
		t.Fatalf("expected 2 commands, got %d: %v", len(cmds), cmds)
	}
	if cmds[0] != "pkill -f app.jar" {
		t.Errorf("cmd[0] should be stop, got: %s", cmds[0])
	}
	if !containsSub(cmds[1], "nohup") || !containsSub(cmds[1], "java -jar app.jar") {
		t.Errorf("cmd[1] should be detached start, got: %s", cmds[1])
	}
	if !containsSub(cmds[1], "cd /opt/app") {
		t.Errorf("detached start should cd to target dir, got: %s", cmds[1])
	}
}

// JavaJar.Deploy 无 stop/start 命令时不调用任何命令
func TestJavaJar_DeployNoStopStart(t *testing.T) {
	proj := config.Project{
		Deploy: config.DeployConfig{Mode: "jar", TargetDir: "/opt/app"},
		Build:  config.BuildConfig{ArtifactFile: "app.jar"},
	}
	d := &JavaJar{project: proj}
	dc := testDeployContext("app")
	host := newTestHost()

	if err := d.Deploy(context.Background(), dc, host); err != nil {
		t.Fatalf("Deploy failed: %v", err)
	}
	// 无 stop/start 时 Deploy 不执行任何命令（备份在 Transfer 阶段）
	cmds := host.Commands()
	if len(cmds) != 0 {
		t.Errorf("expected 0 commands (no stop/start), got %d: %v", len(cmds), cmds)
	}
}

// JavaJar.Deploy start 失败返回错误
func TestJavaJar_DeployStartFails(t *testing.T) {
	proj := config.Project{
		Deploy: config.DeployConfig{
			Mode:     "jar",
			TargetDir: "/opt/app",
			StartCmd: "java -jar app.jar",
		},
		Build: config.BuildConfig{ArtifactFile: "app.jar"},
	}
	d := &JavaJar{project: proj}
	dc := testDeployContext("app")
	host := newTestHost().On("java -jar", "", fmt.Errorf("port in use"))

	err := d.Deploy(context.Background(), dc, host)
	if err == nil || !containsSub(err.Error(), "port in use") {
		t.Fatalf("expected start error, got %v", err)
	}
}

// JavaDocker.Deploy 命令构造（stop+rm + docker run）
func TestJavaDocker_DeployCommands(t *testing.T) {
	proj := config.Project{
		Deploy: config.DeployConfig{
			Mode:          "docker",
			ContainerName: "myapi",
			Ports:         []string{"8080:8080"},
			Env:           []string{"SPRING_PROFILES_ACTIVE=prod"},
		},
		Build: config.BuildConfig{ImageName: "myapi:latest"},
	}
	d := &JavaDocker{project: proj}
	dc := testDeployContext("app")
	host := newTestHost()

	if err := d.Deploy(context.Background(), dc, host); err != nil {
		t.Fatalf("Deploy failed: %v", err)
	}

	cmds := host.Commands()
	if len(cmds) != 3 {
		t.Fatalf("expected 3 commands (stop, rm, run), got %d: %v", len(cmds), cmds)
	}
	if !containsSub(cmds[0], "docker stop") {
		t.Errorf("cmd[0] should be docker stop, got: %s", cmds[0])
	}
	if !containsSub(cmds[1], "docker rm") {
		t.Errorf("cmd[1] should be docker rm, got: %s", cmds[1])
	}
	if !containsSub(cmds[2], "docker run -d") || !containsSub(cmds[2], "--name myapi") || !containsSub(cmds[2], "myapi:latest") {
		t.Errorf("cmd[2] should be docker run, got: %s", cmds[2])
	}
}

// JavaDocker.Deploy docker run 失败
func TestJavaDocker_DeployRunFails(t *testing.T) {
	proj := config.Project{
		Deploy: config.DeployConfig{Mode: "docker", ContainerName: "x"},
		Build:  config.BuildConfig{ImageName: "x:latest"},
	}
	d := &JavaDocker{project: proj}
	dc := testDeployContext("app")
	host := newTestHost().On("docker run", "bind error", fmt.Errorf("exit 125"))

	err := d.Deploy(context.Background(), dc, host)
	if err == nil {
		t.Fatal("expected error")
	}
}

// PythonRaw.Deploy 命令构造
func TestPythonRaw_DeployCommands(t *testing.T) {
	proj := config.Project{
		Deploy: config.DeployConfig{
			Mode:     "raw",
			TargetDir: "/opt/pyapp",
			StopCmd:  "pkill -f main.py",
			StartCmd: "python main.py",
		},
	}
	d := &PythonRaw{project: proj}
	dc := testDeployContext("app")
	host := newTestHost()

	if err := d.Deploy(context.Background(), dc, host); err != nil {
		t.Fatalf("Deploy failed: %v", err)
	}
	cmds := host.Commands()
	// stop + detached start
	if len(cmds) != 2 {
		t.Fatalf("expected 2 commands, got %d: %v", len(cmds), cmds)
	}
	if cmds[0] != "pkill -f main.py" {
		t.Errorf("cmd[0] should be stop, got: %s", cmds[0])
	}
	if !containsSub(cmds[1], "python main.py") || !containsSub(cmds[1], "/opt/pyapp") {
		t.Errorf("cmd[1] should be detached start, got: %s", cmds[1])
	}
}

// PythonDocker.Deploy 命令构造（与 JavaDocker 同构）
func TestPythonDocker_DeployCommands(t *testing.T) {
	proj := config.Project{
		Deploy: config.DeployConfig{
			Mode:          "docker",
			ContainerName: "bot",
			Ports:         []string{"5000:5000"},
		},
		Build: config.BuildConfig{ImageName: "bot:latest"},
	}
	d := &PythonDocker{project: proj}
	dc := testDeployContext("app")
	host := newTestHost()

	if err := d.Deploy(context.Background(), dc, host); err != nil {
		t.Fatalf("Deploy failed: %v", err)
	}
	cmds := host.Commands()
	// docker stop + docker rm + docker run
	if len(cmds) < 2 {
		t.Fatalf("expected at least 2 commands, got %d: %v", len(cmds), cmds)
	}
	lastCmd := cmds[len(cmds)-1]
	if !containsSub(lastCmd, "bot:latest") {
		t.Errorf("docker run should reference image, got: %s", lastCmd)
	}
}

// VueStatic.Deploy 原子切换 + nginx reload
func TestVueStatic_DeployCommands(t *testing.T) {
	proj := config.Project{
		Deploy: config.DeployConfig{
			TargetDir:    "/usr/share/nginx/html/app",
			NginxReload:  true,
			NginxReloadCmd: "systemctl reload nginx",
		},
	}
	d := &VueStatic{project: proj}
	dc := testDeployContext("app")
	host := newTestHost()

	if err := d.Deploy(context.Background(), dc, host); err != nil {
		t.Fatalf("Deploy failed: %v", err)
	}
	cmds := host.Commands()
	// test -d + rm -rf bak + mv old->bak + mv staging->target + nginx reload
	if len(cmds) < 2 {
		t.Fatalf("expected at least 2 commands, got %d: %v", len(cmds), cmds)
	}
	lastCmd := cmds[len(cmds)-1]
	if lastCmd != "systemctl reload nginx" {
		t.Errorf("last cmd should be nginx reload, got: %s", lastCmd)
	}
}

// VueStatic.Deploy nginx reload 失败
func TestVueStatic_DeployNginxFails(t *testing.T) {
	proj := config.Project{
		Deploy: config.DeployConfig{TargetDir: "/x", NginxReload: true},
	}
	d := &VueStatic{project: proj}
	dc := testDeployContext("app")
	host := newTestHost().On("nginx", "", fmt.Errorf("nginx not running"))

	err := d.Deploy(context.Background(), dc, host)
	if err == nil || !containsSub(err.Error(), "nginx") {
		t.Fatalf("expected nginx error, got %v", err)
	}
}

// VueStatic.Deploy 不配 nginx reload 时跳过
func TestVueStatic_DeployNoNginxReload(t *testing.T) {
	proj := config.Project{
		Deploy: config.DeployConfig{TargetDir: "/x", NginxReload: false},
	}
	d := &VueStatic{project: proj}
	dc := testDeployContext("app")
	host := newTestHost()

	if err := d.Deploy(context.Background(), dc, host); err != nil {
		t.Fatalf("Deploy failed: %v", err)
	}
	cmds := host.Commands()
	if len(cmds) < 1 {
		t.Errorf("expected at least 1 swap command, got %d: %v", len(cmds), cmds)
	}
}
