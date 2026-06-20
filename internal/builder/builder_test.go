package builder

import (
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
	// Windows cmd /c "exit 1" 与 Unix "false" 都会返回非零
	var cmd string
	cmd = "exit 1"
	err := Run(cmd, ".")
	if err == nil {
		t.Fatal("expected error for failing command, got nil")
	}
}

func TestRun_PipeAndChain(t *testing.T) {
	// 测试 && 语法支持
	cmd := "echo a && echo b"
	err := Run(cmd, ".")
	if err != nil {
		t.Fatalf("chained command failed: %v", err)
	}
}
