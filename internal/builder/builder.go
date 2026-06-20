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
