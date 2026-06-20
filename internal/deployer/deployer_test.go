package deployer

import (
	"fmt"
	"strings"
	"testing"

	"cicd/internal/config"
)

// 工厂测试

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

// buildDockerRunCmd 测试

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

// 历史测试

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
