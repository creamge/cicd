package deployer

import (
	"context"
	"fmt"

	"cicd/internal/builder"
	"cicd/internal/config"
	"cicd/internal/core"
	"cicd/internal/remote"
	"cicd/internal/transport"
)

type PythonDocker struct {
	project config.Project
}

func (p *PythonDocker) Build(ctx context.Context, dc *core.DeployContext) error {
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

func (p *PythonDocker) Transfer(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	dc.Log.Info(fmt.Sprintf("docker save | ssh docker load (%s)", p.project.Build.ImageName))
	if err := transport.DockerTransfer(p.project.Build.ImageName, ssh); err != nil {
		return fmt.Errorf("docker transfer: %w", err)
	}
	return nil
}

func (p *PythonDocker) Deploy(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	containerName := p.project.Deploy.ContainerName
	imageName := p.project.Build.ImageName
	qName := remote.ShellSingleQuote(containerName)

	dc.Log.Info(fmt.Sprintf("stopping old container %s", containerName))
	ssh.Run(fmt.Sprintf("docker stop %s 2>/dev/null; docker rm %s 2>/dev/null; true", qName, qName))

	runCmd := buildDockerRunCmd(containerName, imageName, p.project.Deploy)
	dc.Log.Info(fmt.Sprintf("docker run: %s", runCmd))
	out, err := ssh.Run(runCmd)
	if err != nil {
		return fmt.Errorf("docker run: %w\n%s", err, out)
	}
	return nil
}
