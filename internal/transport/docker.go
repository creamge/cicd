package transport

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os/exec"

	"cicd/internal/remote"
)

// DockerHost 是 docker 镜像传输所需的远端能力契约。
// 组合了 SSHConnProvider（GetClient 用于 save|load 管道）和 CommandRunner（Run 用于 inspect 校验）。
// *remote.SSHClient 自动满足此接口；测试可用 mock 替代。
type DockerHost interface {
	remote.SSHConnProvider
	remote.CommandRunner
}

// DockerTransfer 通过 docker save → gzip（Go 标准库压缩，跨平台）→ ssh "gunzip | docker load" 传输镜像。
// 与设计 §5.4 一致使用压缩；本地用 compress/gzip 而非外部 gzip 命令，避免依赖宿主装 gzip。
// sshClient 需同时提供底层连接（GetClient）和流式执行（RunStream）以及命令执行（Run）。
func DockerTransfer(localImage string, sshClient DockerHost) error {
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
		_, copyErr := io.Copy(gz, saveStdout)
		closeErr := gz.Close()
		// 传播错误：通过 pipe 的 CloseWithError 让远端 session.Run 感知到流中断
		if copyErr != nil {
			pw.CloseWithError(fmt.Errorf("docker save read: %w", copyErr))
		} else if closeErr != nil {
			pw.CloseWithError(fmt.Errorf("gzip close: %w", closeErr))
		} else {
			pw.Close()
		}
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
