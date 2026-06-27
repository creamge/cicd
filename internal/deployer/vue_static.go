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
	rs := remoteops.New(dc.RemoteOS, ssh.Run)
	stagingDir := v.project.Deploy.TargetDir + ".new"
	dc.Log.Info(fmt.Sprintf("uploading %s → %s (staging)", v.project.Build.ArtifactDir, stagingDir))
	// 清理残留的暂存目录
	rs.RemoveDir(stagingDir)
	if err := transport.UploadDir(ssh, dc.Artifact, stagingDir); err != nil {
		return fmt.Errorf("vue transfer: %w", err)
	}
	return nil
}

func (v *VueStatic) Deploy(ctx context.Context, dc *core.DeployContext, ssh Host) error {
	targetDir := v.project.Deploy.TargetDir
	stagingDir := targetDir + ".new"
	rs := remoteops.New(dc.RemoteOS, ssh.Run)

	// 原子切换：旧目录改名备份 → 暂存目录提升为正式目录
	dc.Log.Info(fmt.Sprintf("swapping %s → %s", stagingDir, targetDir))
	bakDir := targetDir + ".bak"
	if rs.DirExists(targetDir) {
		rs.RemoveDir(bakDir)
		rs.MovePath(targetDir, bakDir)
	}
	if out, err := rs.MovePath(stagingDir, targetDir); err != nil {
		return fmt.Errorf("vue swap: %w\n%s", err, out)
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
