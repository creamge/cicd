package deployer

import (
	"fmt"
	"strings"
	"testing"

	"cicd/internal/config"
)

// helper: 隔离 HOME 并写入若干历史记录
func seedHistory(t *testing.T, projectName string, records []HistoryRecord) {
	t.Helper()
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	for _, rec := range records {
		if err := AppendHistory(projectName, rec); err != nil {
			t.Fatalf("seed AppendHistory: %v", err)
		}
	}
}

// Rollback 默认（无 target）→ 倒数第二条
func TestRollback_DefaultPreviousVersion(t *testing.T) {
	seedHistory(t, "app", []HistoryRecord{
		{Commit: "c1", Deployer: "java_docker", Image: "img:v1", Status: "success"},
		{Commit: "c2", Deployer: "java_docker", Image: "img:v2", Status: "success"}, // 当前线上
	})
	project := config.Project{
		Deploy: config.DeployConfig{Mode: "docker", ContainerName: "api"},
	}
	server := config.Server{Host: "h", User: "u"}
	host := newTestHost()

	err := RollbackWithHost("app", "", project, server, func(config.Server) (Host, error) {
		return host, nil
	})
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	// 应该 run 了 img:v1（倒数第二条的镜像）
	cmds := host.Commands()
	found := false
	for _, c := range cmds {
		if strings.Contains(c, "img:v1") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("rollback should use previous image img:v1, cmds: %v", cmds)
	}
}

// 只有 1 条历史时，无法回滚
func TestRollback_NoPreviousVersion(t *testing.T) {
	seedHistory(t, "app", []HistoryRecord{
		{Commit: "only", Deployer: "java_docker", Image: "img:v1", Status: "success"},
	})
	err := RollbackWithHost("app", "", config.Project{}, config.Server{},
		func(config.Server) (Host, error) { return newTestHost(), nil })
	if err == nil || !strings.Contains(err.Error(), "no previous version") {
		t.Fatalf("expected no-previous error, got %v", err)
	}
}

// 无历史记录
func TestRollback_NoHistory(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	err := RollbackWithHost("empty", "", config.Project{}, config.Server{},
		func(config.Server) (Host, error) { return newTestHost(), nil })
	if err == nil || !strings.Contains(err.Error(), "no history") {
		t.Fatalf("expected no-history error, got %v", err)
	}
}

// 指定 commit 回滚
func TestRollback_ByCommit(t *testing.T) {
	seedHistory(t, "app", []HistoryRecord{
		{Commit: "aaa", Deployer: "java_docker", Image: "img:v1", Status: "success"},
		{Commit: "bbb", Deployer: "java_docker", Image: "img:v2", Status: "success"},
		{Commit: "ccc", Deployer: "java_docker", Image: "img:v3", Status: "success"},
	})
	project := config.Project{Deploy: config.DeployConfig{Mode: "docker", ContainerName: "api"}}
	host := newTestHost()

	err := RollbackWithHost("app", "aaa", project, config.Server{},
		func(config.Server) (Host, error) { return host, nil })
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	// 应该用了 img:v1（commit aaa 对应的）
	for _, c := range host.Commands() {
		if strings.Contains(c, "img:v1") {
			return // 成功
		}
	}
	t.Errorf("rollback by commit should use img:v1, cmds: %v", host.Commands())
}

// 指定 index 回滚
func TestRollback_ByIndex(t *testing.T) {
	seedHistory(t, "app", []HistoryRecord{
		{Commit: "c0", Deployer: "java_docker", Image: "img:v0", Status: "success"},
		{Commit: "c1", Deployer: "java_docker", Image: "img:v1", Status: "success"},
	})
	project := config.Project{Deploy: config.DeployConfig{Mode: "docker", ContainerName: "api"}}
	host := newTestHost()

	err := RollbackWithHost("app", "0", project, config.Server{},
		func(config.Server) (Host, error) { return host, nil })
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	for _, c := range host.Commands() {
		if strings.Contains(c, "img:v0") {
			return
		}
	}
	t.Errorf("rollback by index 0 should use img:v0, cmds: %v", host.Commands())
}

// target 不存在
func TestRollback_TargetNotFound(t *testing.T) {
	seedHistory(t, "app", []HistoryRecord{
		{Commit: "real", Deployer: "java_docker", Image: "img:v1", Status: "success"},
	})
	err := RollbackWithHost("app", "nonexistent", config.Project{}, config.Server{},
		func(config.Server) (Host, error) { return newTestHost(), nil })
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected not-found error, got %v", err)
	}
}

// Java JAR 回滚命令构造
func TestRollback_JavaJar(t *testing.T) {
	seedHistory(t, "app", []HistoryRecord{
		{Commit: "old", Deployer: "java_jar", Artifact: "app.jar", Status: "success"},
		{Commit: "new", Deployer: "java_jar", Artifact: "app.jar", Status: "success"},
	})
	project := config.Project{
		Deploy: config.DeployConfig{
			Mode:      "jar",
			TargetDir: "/opt/app",
			StopCmd:   "pkill -f app.jar",
			StartCmd:  "java -jar app.jar",
		},
		Build: config.BuildConfig{ArtifactFile: "target/app.jar"},
	}
	host := newTestHost()

	err := RollbackWithHost("app", "", project, config.Server{},
		func(config.Server) (Host, error) { return host, nil })
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	cmds := host.Commands()
	// 期望：stop, restore bak, detached start
	if len(cmds) < 2 {
		t.Errorf("jar rollback should issue multiple cmds, got %d: %v", len(cmds), cmds)
	}
	// 第一条应该是 stop
	if cmds[0] != "pkill -f app.jar" {
		t.Errorf("cmd[0] should be stop, got: %s", cmds[0])
	}
	// 有 detached start
	hasDetached := false
	for _, c := range cmds {
		if strings.HasPrefix(c, "DETACHED") {
			hasDetached = true
		}
	}
	if !hasDetached {
		t.Errorf("jar rollback should have detached start, cmds: %v", cmds)
	}
}

// Vue static 回滚命令构造
func TestRollback_VueStatic(t *testing.T) {
	seedHistory(t, "app", []HistoryRecord{
		{Commit: "old", Deployer: "vue_static", Artifact: "dist", Status: "success"},
		{Commit: "new", Deployer: "vue_static", Artifact: "dist", Status: "success"},
	})
	project := config.Project{
		Deploy: config.DeployConfig{
			TargetDir:    "/usr/share/nginx/html/app",
			NginxReload:  true,
			NginxReloadCmd: "nginx -s reload",
		},
	}
	host := newTestHost()

	err := RollbackWithHost("app", "", project, config.Server{},
		func(config.Server) (Host, error) { return host, nil })
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	cmds := host.Commands()
	// 期望：restore bak dir + nginx reload
	foundRestore := false
	foundReload := false
	for _, c := range cmds {
		if strings.Contains(c, "mv") && strings.Contains(c, ".bak") {
			foundRestore = true
		}
		if c == "nginx -s reload" {
			foundReload = true
		}
	}
	if !foundRestore {
		t.Errorf("vue rollback should restore .bak dir, cmds: %v", cmds)
	}
	if !foundReload {
		t.Errorf("vue rollback should reload nginx, cmds: %v", cmds)
	}
}

// 不支持的 deployer 类型
func TestRollback_UnsupportedDeployer(t *testing.T) {
	seedHistory(t, "app", []HistoryRecord{
		{Commit: "a", Deployer: "exotic_type", Status: "success"},
		{Commit: "b", Deployer: "exotic_type", Status: "success"},
	})
	err := RollbackWithHost("app", "", config.Project{}, config.Server{},
		func(config.Server) (Host, error) { return newTestHost(), nil })
	if err == nil || !strings.Contains(err.Error(), "not implemented") {
		t.Fatalf("expected unsupported error, got %v", err)
	}
}

// SSH 工厂失败
func TestRollback_SSHFails(t *testing.T) {
	seedHistory(t, "app", []HistoryRecord{
		{Commit: "a", Deployer: "java_docker", Image: "v1", Status: "success"},
		{Commit: "b", Deployer: "java_docker", Image: "v2", Status: "success"},
	})
	err := RollbackWithHost("app", "", config.Project{}, config.Server{},
		func(config.Server) (Host, error) { return nil, fmt.Errorf("connection refused") })
	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("expected ssh error, got %v", err)
	}
}
