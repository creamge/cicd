// Package proxy 提供 Nginx / Caddy 反向代理及静态站点配置的自动生成与部署能力。
// 在 deploy 阶段之后调用 Setup()，通过 SSH 在远端服务器上写入配置文件并 reload。
package proxy

import (
	"fmt"

	"cicd/internal/config"
	"cicd/internal/remoteops"
)

// RunFunc 是远端命令执行能力的抽象，实际为 *remote.SSHClient.Run。
// proxy 包不直接依赖 remote/deployer，保持低耦合。
type RunFunc = remoteops.RunFunc

// Setup 根据配置在远端服务器上配置反向代理或静态站点。
// - backend_port > 0：反向代理到 localhost:<port>
// - backend_port = 0：配置为静态站点（root + try_files / file_server）
// - osType: "linux" 或 "windows"（由 pipeline 从远端探测获取）
func Setup(run RunFunc, rp config.ReverseProxyConfig, deploy config.DeployConfig, osType string) error {
	switch rp.Type {
	case "nginx":
		return setupNginx(run, rp, deploy, osType)
	case "caddy":
		return setupCaddy(run, rp, deploy, osType)
	default:
		return fmt.Errorf("unsupported proxy type: %q", rp.Type)
	}
}
