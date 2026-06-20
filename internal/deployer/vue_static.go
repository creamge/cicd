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

type VueStatic struct {
	project config.Project
}

func (v *VueStatic) Build(ctx context.Context, dc *core.DeployContext) error {
	cmd := v.project.Build.Command
	if cmd == "" {
		return fmt.Errorf("vue project: build.command is required")
	}
	dc.Log.Info(fmt.Sprintf("running: %s", cmd))
	if err := builder.Run(cmd, dc.WorkDir); err != nil {
		return fmt.Errorf("vue build: %w", err)
	}

	// 设置产物路径
	dc.Artifact = filepath.Join(dc.WorkDir, v.project.Build.ArtifactDir)
	return nil
}

func (v *VueStatic) Transfer(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	// 先传到暂存目录 target_dir.new，Deploy 阶段再原子切换，
	// 避免传输中途失败留下"半新半旧"的目录。
	stagingDir := v.project.Deploy.TargetDir + ".new"
	dc.Log.Info(fmt.Sprintf("uploading %s → %s (staging)", v.project.Build.ArtifactDir, stagingDir))
	if out, err := ssh.Run(fmt.Sprintf("rm -rf %s", remote.ShellSingleQuote(stagingDir))); err != nil {
		return fmt.Errorf("clear stale staging: %w\n%s", err, out)
	}
	if err := transport.UploadDir(ssh, dc.Artifact, stagingDir); err != nil {
		return fmt.Errorf("vue transfer: %w", err)
	}
	return nil
}

func (v *VueStatic) Deploy(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	targetDir := v.project.Deploy.TargetDir
	stagingDir := targetDir + ".new"
	qTarget := remote.ShellSingleQuote(targetDir)
	qStaging := remote.ShellSingleQuote(stagingDir)
	qBak := remote.ShellSingleQuote(targetDir + ".bak")
	// 原子切换：旧目录改名备份 → 暂存目录提升为正式目录（同分区 mv 为原子操作）
	dc.Log.Info(fmt.Sprintf("swapping %s → %s", stagingDir, targetDir))
	swapOut, err := ssh.Run(fmt.Sprintf(
		"if [ -d %s ]; then rm -rf %s; mv %s %s; fi; mv %s %s",
		qTarget, qBak, qTarget, qBak, qStaging, qTarget))
	if err != nil {
		return fmt.Errorf("vue swap: %w\n%s", err, swapOut)
	}
	if v.project.Deploy.NginxReload {
		reloadCmd := v.project.Deploy.NginxReloadCmd
		if reloadCmd == "" {
			reloadCmd = "nginx -s reload"
		}
		dc.Log.Info(fmt.Sprintf("reloading nginx: %s", reloadCmd))
		out, err := ssh.Run(reloadCmd)
		if err != nil {
			return fmt.Errorf("nginx reload: %w\n%s", err, out)
		}
	}
	return nil
}
