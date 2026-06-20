package deployer

import (
	"context"
	"fmt"
	"path/filepath"

	"cicd/internal/builder"
	"cicd/internal/config"
	"cicd/internal/core"
	"cicd/internal/remote"
	"cicd/internal/transport"
)

type JavaJar struct {
	project config.Project
}

func (j *JavaJar) Build(ctx context.Context, dc *core.DeployContext) error {
	cmd := j.project.Build.Command
	if cmd == "" {
		return fmt.Errorf("java jar project: build.command is required")
	}
	dc.Log.Info(fmt.Sprintf("running: %s", cmd))
	if err := builder.Run(cmd, dc.WorkDir); err != nil {
		return fmt.Errorf("java build: %w", err)
	}

	dc.Artifact = filepath.Join(dc.WorkDir, j.project.Build.ArtifactFile)
	return nil
}

func (j *JavaJar) Transfer(ctx context.Context, dc *core.DeployContext, ssh *remote.SSHClient) error {
	targetDir := j.project.Deploy.TargetDir
	artifactName := filepath.Base(dc.Artifact)
	remotePath := fmt.Sprintf("%s/%s", targetDir, artifactName)

	dc.Log.Info(fmt.Sprintf("uploading %s → %s", artifactName, remotePath))
	if err := transport.UploadFile(ssh, dc.Artifact, remotePath); err != nil {
		return fmt.Errorf("java jar transfer: %w", err)
	}
	return nil
}

func (j *JavaJar) Deploy(ctx context.Context, dc *core.DeployContext, ssh *remote.SSHClient) error {
	targetDir := j.project.Deploy.TargetDir
	artifactName := filepath.Base(j.project.Build.ArtifactFile)

	// 备份旧 jar
	bakName := fmt.Sprintf("%s.bak", artifactName)
	dc.Log.Info(fmt.Sprintf("backing up old %s", artifactName))
	ssh.Run(fmt.Sprintf("test -f %s/%s && mv %s/%s %s/%s || true",
		targetDir, artifactName, targetDir, artifactName, targetDir, bakName))

	// stop 旧进程
	if j.project.Deploy.StopCmd != "" {
		dc.Log.Info("stopping old process")
		ssh.Run(j.project.Deploy.StopCmd)
	}

	// start 新进程（后台执行，避免 SSH 会话挂起，见 remote.RunDetached）
	if j.project.Deploy.StartCmd != "" {
		dc.Log.Info("starting new process")
		fullCmd := fmt.Sprintf("cd %s && %s", targetDir, j.project.Deploy.StartCmd)
		logPath := fmt.Sprintf("%s/deploy-app.log", targetDir)
		out, err := ssh.RunDetached(fullCmd, logPath)
		if err != nil {
			return fmt.Errorf("java jar start: %w\n%s", err, out)
		}
	}

	return nil
}
