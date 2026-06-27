package deployer

import (
	"context"
	"fmt"
	"strings"

	"cicd/internal/builder"
	"cicd/internal/config"
	"cicd/internal/core"
	"cicd/internal/remote"
	"cicd/internal/transport"
)

type JavaDocker struct {
	project config.Project
}

func (j *JavaDocker) Build(ctx context.Context, dc *core.DeployContext) error {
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

func (j *JavaDocker) Transfer(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	dc.Log.Info(fmt.Sprintf("docker save | ssh docker load (%s)", j.project.Build.ImageName))
	if err := transport.DockerTransfer(j.project.Build.ImageName, ssh); err != nil {
		return fmt.Errorf("docker transfer: %w", err)
	}
	return nil
}

func (j *JavaDocker) Deploy(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	containerName := j.project.Deploy.ContainerName
	imageName := j.project.Build.ImageName
	qName := remote.ShellSingleQuote(containerName)

	// stop + rm 旧容器（分开执行避免 shell 分隔符差异）
	dc.Log.Info(fmt.Sprintf("stopping old container %s", containerName))
	ssh.Run(fmt.Sprintf("docker stop %s", qName))
	ssh.Run(fmt.Sprintf("docker rm %s", qName))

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
		// 复用 remote.ShellSingleQuote 包裹整个 KEY=VAL，防止远端 shell 对 $、空格、反引号等做二次解析
		parts = append(parts, "-e", remote.ShellSingleQuote(e))
	}
	parts = append(parts, imageName)
	return strings.Join(parts, " ")
}
