package deployer

import (
	"context"
	"fmt"

	"cicd/internal/builder"
	"cicd/internal/config"
	"cicd/internal/core"
	"cicd/internal/remoteops"
	"cicd/internal/transport"
)

type PythonRaw struct {
	project config.Project
}

func (p *PythonRaw) Build(ctx context.Context, dc *core.DeployContext) error {
	// 如果有 build.command（如 pip install -r requirements.txt）
	if p.project.Build.Command != "" {
		dc.Log.Info(fmt.Sprintf("running: %s", p.project.Build.Command))
		if err := builder.Run(p.project.Build.Command, dc.WorkDir); err != nil {
			return fmt.Errorf("python raw build: %w", err)
		}
	}

	// 产物是整个源码目录
	dc.Artifact = dc.WorkDir
	return nil
}

func (p *PythonRaw) Transfer(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	targetDir := p.project.Deploy.TargetDir
	dc.Log.Info(fmt.Sprintf("uploading source → %s", targetDir))
	if err := transport.UploadDir(ssh, dc.WorkDir, targetDir); err != nil {
		return fmt.Errorf("python raw transfer: %w", err)
	}
	return nil
}

func (p *PythonRaw) Deploy(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	targetDir := p.project.Deploy.TargetDir

	// stop 旧进程
	if p.project.Deploy.StopCmd != "" {
		dc.Log.Info("stopping old process")
		if out, err := ssh.Run(p.project.Deploy.StopCmd); err != nil {
			dc.Log.Warn(fmt.Sprintf("stop command failed (continuing): %v\n%s", err, out))
		}
	}

	// start 新进程（后台执行，避免 SSH 会话挂起，见 remoteops.RunDetached）
	if p.project.Deploy.StartCmd != "" {
		dc.Log.Info("starting new process")
		rs := remoteops.New(dc.RemoteOS, ssh.Run)
		cdPrefix := "cd"
		if !rs.IsLinux() {
			cdPrefix = "cd /d"
		}
		fullCmd := fmt.Sprintf("%s %s && %s", cdPrefix, targetDir, p.project.Deploy.StartCmd)
		logPath := fmt.Sprintf("%s/deploy-app.log", targetDir)
		out, err := rs.RunDetached(fullCmd, logPath)
		if err != nil {
			return fmt.Errorf("python raw start: %w\n%s", err, out)
		}
	}
	return nil
}
