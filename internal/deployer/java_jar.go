package deployer

import (
	"context"
	"fmt"
	"path/filepath"

	"cicd/internal/builder"
	"cicd/internal/config"
	"cicd/internal/core"
	"cicd/internal/remoteops"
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

func (j *JavaJar) Transfer(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	targetDir := j.project.Deploy.TargetDir
	artifactName := filepath.Base(dc.Artifact)
	remotePath := fmt.Sprintf("%s/%s", targetDir, artifactName)
	rs := remoteops.New(dc.RemoteOS, ssh.Run)

	// 备份旧 jar（在上传前执行，避免新文件被备份覆盖）
	bakPath := fmt.Sprintf("%s/%s", targetDir, artifactName+".bak")
	if rs.FileExists(remotePath) {
		dc.Log.Info(fmt.Sprintf("backing up old %s", artifactName))
		rs.RemoveDir(bakPath) // 清理上次备份
		rs.MovePath(remotePath, bakPath)
	}

	dc.Log.Info(fmt.Sprintf("uploading %s → %s", artifactName, remotePath))
	if err := transport.UploadFile(ssh, dc.Artifact, remotePath); err != nil {
		return fmt.Errorf("java jar transfer: %w", err)
	}
	return nil
}

func (j *JavaJar) Deploy(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	targetDir := j.project.Deploy.TargetDir
	rs := remoteops.New(dc.RemoteOS, ssh.Run)

	// stop 旧进程
	if j.project.Deploy.StopCmd != "" {
		dc.Log.Info("stopping old process")
		if out, err := ssh.Run(j.project.Deploy.StopCmd); err != nil {
			dc.Log.Warn(fmt.Sprintf("stop command failed (continuing): %v\n%s", err, out))
		}
	}

	// start 新进程（后台执行，避免 SSH 会话挂起）
	if j.project.Deploy.StartCmd != "" {
		dc.Log.Info("starting new process")
		cdPrefix := "cd"
		if !rs.IsLinux() {
			cdPrefix = "cd /d"
		}
		fullCmd := fmt.Sprintf("%s %s && %s", cdPrefix, targetDir, j.project.Deploy.StartCmd)
		logPath := fmt.Sprintf("%s/deploy-app.log", targetDir)
		out, err := rs.RunDetached(fullCmd, logPath)
		if err != nil {
			return fmt.Errorf("java jar start: %w\n%s", err, out)
		}
	}

	return nil
}
