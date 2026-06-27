package proxy

import (
	"fmt"
	"strings"
	"text/template"

	"cicd/internal/config"
	"cicd/internal/remoteops"
)

// nginxTmplBackend 反向代理模板
const nginxTmplBackend = `server {
    listen 80;
    server_name {{.Domain}};

    location / {
        proxy_pass http://localhost:{{.BackendPort}};
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
`

// nginxTmplStatic 静态站点模板
const nginxTmplStatic = `server {
    listen 80;
    server_name {{.Domain}};
    root {{.TargetDir}};
    index index.html;

    location / {
        try_files $uri $uri/ /index.html;
    }
}
`

type nginxData struct {
	Domain      string
	BackendPort int
	TargetDir   string
}

func setupNginx(run RunFunc, rp config.ReverseProxyConfig, deploy config.DeployConfig, osType string) error {
	rs := remoteops.New(osType, run)

	// 1. 前置检查
	if err := checkNginxInstalled(run, osType); err != nil {
		return err
	}

	// 2. 探测或使用用户指定的配置目录
	var configDir, enabledDir string
	if rp.ConfigDir != "" {
		configDir = rp.ConfigDir
		enabledDir = configDir
	} else {
		np := detectNginx(run, osType)
		configDir = np.configDir
		enabledDir = np.enabledDir
	}

	confName := fmt.Sprintf("%s.conf", rp.Domain)
	remotePath := fmt.Sprintf("%s/%s", configDir, confName)

	// 3. 渲染配置
	data := nginxData{
		Domain:      rp.Domain,
		BackendPort: rp.BackendPort,
		TargetDir:   deploy.TargetDir,
	}
	configContent, err := renderNginx(data)
	if err != nil {
		return fmt.Errorf("render nginx config: %w", err)
	}

	// 4. 创建目录
	mkdirArgs := configDir
	if enabledDir != configDir {
		mkdirArgs += " " + enabledDir
	}
	if _, err := rs.MkdirAll(mkdirArgs); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}

	// 5. 写入配置
	if _, err := rs.WriteFile(remotePath, configContent, "NGINX_EOF"); err != nil {
		return fmt.Errorf("write nginx config: %w", err)
	}

	// 6. 启用配置（sites-available 模式才需要 symlink）
	if enabledDir != configDir {
		symlink := fmt.Sprintf("%s/%s", enabledDir, confName)
		if _, err := rs.Symlink(remotePath, symlink); err != nil {
			return fmt.Errorf("symlink nginx config: %w", err)
		}
	}

	// 7. 校验配置
	if out, err := run("nginx -t"); err != nil {
		return fmt.Errorf("nginx config test failed: %w\n%s", err, out)
	}

	// 8. reload
	reloadCmd := deploy.NginxReloadCmd
	if reloadCmd == "" {
		reloadCmd = "nginx -s reload"
	}
	if out, err := run(reloadCmd); err != nil {
		return fmt.Errorf("nginx reload: %w\n%s", err, out)
	}

	return nil
}

func renderNginx(data nginxData) (string, error) {
	var tmpl string
	if data.BackendPort > 0 {
		tmpl = nginxTmplBackend
	} else {
		tmpl = nginxTmplStatic
	}

	t, err := template.New("nginx").Parse(tmpl)
	if err != nil {
		return "", err
	}

	var buf strings.Builder
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
