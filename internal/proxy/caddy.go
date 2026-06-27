package proxy

import (
	"fmt"
	"strings"
	"text/template"

	"cicd/internal/config"
	"cicd/internal/remoteops"
)

// caddyTmplBackend 反向代理模板（Caddy 自动管理 Let's Encrypt SSL）
const caddyTmplBackend = `{{.Domain}} {
    reverse_proxy localhost:{{.BackendPort}}
}
`

// caddyTmplStatic 静态站点模板
const caddyTmplStatic = `{{.Domain}} {
    root * {{.TargetDir}}
    try_files {path} /index.html
    file_server
}
`

// defaultCaddyConfDir Caddy 配置片段默认目录（需主 Caddyfile 已 import 此目录）
var defaultCaddyConfDir = map[string]string{
	"linux":   "/etc/caddy/conf.d",
	"windows": `C:\caddy\conf.d`,
}

type caddyData struct {
	Domain      string
	BackendPort int
	TargetDir   string
}

func setupCaddy(run RunFunc, rp config.ReverseProxyConfig, deploy config.DeployConfig, osType string) error {
	rs := remoteops.New(osType, run)

	// 1. 前置检查
	if err := checkCaddyInstalled(run, osType); err != nil {
		return err
	}

	// 2. 确定配置目录
	confDir := rp.ConfigDir
	if confDir == "" {
		if d, ok := defaultCaddyConfDir[osType]; ok {
			confDir = d
		} else {
			confDir = defaultCaddyConfDir["linux"]
		}
	}

	confName := fmt.Sprintf("%s.conf", rp.Domain)
	remotePath := fmt.Sprintf("%s/%s", confDir, confName)

	// 3. 渲染配置
	data := caddyData{
		Domain:      rp.Domain,
		BackendPort: rp.BackendPort,
		TargetDir:   deploy.TargetDir,
	}
	configContent, err := renderCaddy(data)
	if err != nil {
		return fmt.Errorf("render caddy config: %w", err)
	}

	// 4. 创建目录
	if _, err := rs.MkdirAll(confDir); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}

	// 5. 写入配置
	if _, err := rs.WriteFile(remotePath, configContent, "CADDY_EOF"); err != nil {
		return fmt.Errorf("write caddy config: %w", err)
	}

	// 6. reload
	if rs.IsLinux() {
		reloadCmds := []string{
			"caddy reload --config /etc/caddy/Caddyfile 2>/dev/null",
			"systemctl reload caddy 2>/dev/null",
		}
		reloaded := false
		for _, cmd := range reloadCmds {
			if _, err := run(cmd); err == nil {
				reloaded = true
				break
			}
		}
		if !reloaded {
			return fmt.Errorf("caddy reload: no reload method succeeded")
		}
	} else {
		// Windows: 尝试 caddy reload
		if _, err := run(`caddy reload --config C:\caddy\Caddyfile 2>nul`); err != nil {
			// fallback: restart service
			if _, err := run("net stop caddy & net start caddy"); err != nil {
				return fmt.Errorf("caddy reload failed: %w", err)
			}
		}
	}

	return nil
}

func renderCaddy(data caddyData) (string, error) {
	var tmpl string
	if data.BackendPort > 0 {
		tmpl = caddyTmplBackend
	} else {
		tmpl = caddyTmplStatic
	}

	t, err := template.New("caddy").Parse(tmpl)
	if err != nil {
		return "", err
	}

	var buf strings.Builder
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
