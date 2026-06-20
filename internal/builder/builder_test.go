package builder

import (
	"strings"
	"testing"
)

func TestRun_Echo(t *testing.T) {
	cmd := "echo hello"
	err := Run(cmd, ".")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
}

func TestRun_FailingCommand(t *testing.T) {
	cmd := "exit 1"
	err := Run(cmd, ".")
	if err == nil {
		t.Fatal("expected error for failing command, got nil")
	}
}

func TestRun_PipeAndChain(t *testing.T) {
	cmd := "echo a && echo b"
	err := Run(cmd, ".")
	if err != nil {
		t.Fatalf("chained command failed: %v", err)
	}
}

func TestRunWithOutput_Success(t *testing.T) {
	out, err := RunWithOutput("echo test-output", ".")
	if err != nil {
		t.Fatalf("RunWithOutput failed: %v", err)
	}
	if !strings.Contains(out, "test-output") {
		t.Errorf("output should contain 'test-output', got: %q", out)
	}
}

func TestRunWithOutput_FailingCommand(t *testing.T) {
	out, err := RunWithOutput("exit 1", ".")
	if err == nil {
		t.Fatal("expected error for failing command, got nil")
	}
	// 失败时也应返回输出（可能为空）
	_ = out
}

func TestRun_NonexistentWorkDir(t *testing.T) {
	err := Run("echo hello", "/nonexistent/directory/xyz")
	if err == nil {
		t.Fatal("expected error for nonexistent work directory, got nil")
	}
}

func TestRunWithOutput_NonexistentWorkDir(t *testing.T) {
	_, err := RunWithOutput("echo hello", "/nonexistent/directory/xyz")
	if err == nil {
		t.Fatal("expected error for nonexistent work directory, got nil")
	}
}

func TestRun_EmptyCommand(t *testing.T) {
	// 空命令在 sh -c / cmd /c 下不应出错（只是什么都不做）
	err := Run("", ".")
	// 空命令可能成功也可能失败（取决于 shell），不严格断言
	_ = err
}

func TestRunWithOutput_MultiLineOutput(t *testing.T) {
	// 测试多行输出
	out, err := RunWithOutput("echo line1 && echo line2", ".")
	if err != nil {
		t.Fatalf("RunWithOutput failed: %v", err)
	}
	if !strings.Contains(out, "line1") || !strings.Contains(out, "line2") {
		t.Errorf("output should contain both lines, got: %q", out)
	}
}
