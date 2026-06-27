package proxy

import (
	"fmt"
	"strings"
	"testing"

	"cicd/internal/config"
)

func TestRenderNginx_Backend(t *testing.T) {
	data := nginxData{Domain: "api.example.com", BackendPort: 8080}
	out, err := renderNginx(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "server_name api.example.com;") {
		t.Errorf("missing server_name, got:\n%s", out)
	}
	if !strings.Contains(out, "proxy_pass http://localhost:8080;") {
		t.Errorf("missing proxy_pass, got:\n%s", out)
	}
}

func TestRenderNginx_Static(t *testing.T) {
	data := nginxData{Domain: "admin.example.com", BackendPort: 0, TargetDir: "/usr/share/nginx/html/admin"}
	out, err := renderNginx(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "root /usr/share/nginx/html/admin;") {
		t.Errorf("missing root, got:\n%s", out)
	}
	if !strings.Contains(out, "try_files") {
		t.Errorf("missing try_files, got:\n%s", out)
	}
}

func TestRenderCaddy_Backend(t *testing.T) {
	data := caddyData{Domain: "api.example.com", BackendPort: 8080}
	out, err := renderCaddy(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "api.example.com") {
		t.Errorf("missing domain, got:\n%s", out)
	}
	if !strings.Contains(out, "reverse_proxy localhost:8080") {
		t.Errorf("missing reverse_proxy, got:\n%s", out)
	}
}

func TestRenderCaddy_Static(t *testing.T) {
	data := caddyData{Domain: "admin.example.com", BackendPort: 0, TargetDir: "/usr/share/nginx/html/admin"}
	out, err := renderCaddy(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "admin.example.com") {
		t.Errorf("missing domain, got:\n%s", out)
	}
	if !strings.Contains(out, "root * /usr/share/nginx/html/admin") {
		t.Errorf("missing root, got:\n%s", out)
	}
}

// --- Setup 集成测试（自动探测 fallback 路径） ---

func TestSetup_NginxBackend(t *testing.T) {
	var cmds []string
	run := func(cmd string) (string, error) {
		cmds = append(cmds, cmd)
		return "", nil
	}

	rp := config.ReverseProxyConfig{Type: "nginx", Domain: "api.example.com", BackendPort: 8080}
	deploy := config.DeployConfig{TargetDir: "/opt/apps/api"}

	if err := Setup(run, rp, deploy, "linux"); err != nil {
		t.Fatal(err)
	}

	foundWrite := false
	for _, c := range cmds {
		if strings.Contains(c, "cat >") && strings.Contains(c, "api.example.com.conf") {
			foundWrite = true
			if !strings.Contains(c, "proxy_pass http://localhost:8080;") {
				t.Error("write cmd missing proxy_pass directive")
			}
		}
	}
	if !foundWrite {
		t.Errorf("did not find nginx write command in:\n%s", strings.Join(cmds, "\n"))
	}

	// Verify nginx -t was called
	foundTest := false
	for _, c := range cmds {
		if c == "nginx -t" {
			foundTest = true
			break
		}
	}
	if !foundTest {
		t.Error("missing nginx -t")
	}
}

func TestSetup_CaddyBackend(t *testing.T) {
	var cmds []string
	run := func(cmd string) (string, error) {
		cmds = append(cmds, cmd)
		return "", nil
	}

	rp := config.ReverseProxyConfig{Type: "caddy", Domain: "api.example.com", BackendPort: 8080}
	deploy := config.DeployConfig{}

	if err := Setup(run, rp, deploy, "linux"); err != nil {
		t.Fatal(err)
	}

	foundWrite := false
	for _, c := range cmds {
		if strings.Contains(c, "cat >") && strings.Contains(c, "caddy") && strings.Contains(c, "api.example.com.conf") {
			foundWrite = true
			if !strings.Contains(c, "reverse_proxy localhost:8080") {
				t.Error("write cmd missing reverse_proxy")
			}
		}
	}
	if !foundWrite {
		t.Errorf("did not find caddy write command in:\n%s", strings.Join(cmds, "\n"))
	}
}

func TestSetup_NginxStatic(t *testing.T) {
	var cmds []string
	run := func(cmd string) (string, error) {
		cmds = append(cmds, cmd)
		return "", nil
	}

	rp := config.ReverseProxyConfig{Type: "nginx", Domain: "admin.example.com"}
	deploy := config.DeployConfig{TargetDir: "/usr/share/nginx/html/admin"}

	if err := Setup(run, rp, deploy, "linux"); err != nil {
		t.Fatal(err)
	}

	foundStatic := false
	for _, c := range cmds {
		if strings.Contains(c, "admin.example.com") && strings.Contains(c, "try_files") {
			foundStatic = true
		}
	}
	if !foundStatic {
		t.Error("missing static site config commands")
	}
}

// --- 自定义 config_dir 测试 ---

func TestSetup_NginxCustomDir(t *testing.T) {
	var cmds []string
	run := func(cmd string) (string, error) {
		cmds = append(cmds, cmd)
		return "", nil
	}

	rp := config.ReverseProxyConfig{
		Type:        "nginx",
		Domain:      "api.example.com",
		BackendPort: 8080,
		ConfigDir:   "/home/me/nginx-conf",
	}

	if err := Setup(run, rp, config.DeployConfig{}, "linux"); err != nil {
		t.Fatal(err)
	}

	foundWrite := false
	for _, c := range cmds {
		if strings.Contains(c, "/home/me/nginx-conf/api.example.com.conf") {
			foundWrite = true
			if !strings.Contains(c, "proxy_pass") {
				t.Error("custom dir config missing proxy_pass")
			}
			break
		}
	}
	if !foundWrite {
		t.Errorf("did not find write to custom config dir in:\n%s", strings.Join(cmds, "\n"))
	}

	// 自定义 configDir 模式不应创建 symlink（是 conf.d 单目录风格）
	for _, c := range cmds {
		if strings.Contains(c, "ln -sf") {
			t.Error("symlink should not be created when configDir is user-specified")
		}
	}
}

func TestSetup_CaddyCustomDir(t *testing.T) {
	var cmds []string
	run := func(cmd string) (string, error) {
		cmds = append(cmds, cmd)
		return "", nil
	}

	rp := config.ReverseProxyConfig{
		Type:      "caddy",
		Domain:    "api.example.com",
		ConfigDir: "/opt/caddy/sites",
	}

	if err := Setup(run, rp, config.DeployConfig{}, "linux"); err != nil {
		t.Fatal(err)
	}

	foundWrite := false
	for _, c := range cmds {
		if strings.Contains(c, "/opt/caddy/sites/api.example.com.conf") {
			foundWrite = true
			break
		}
	}
	if !foundWrite {
		t.Errorf("did not find write to custom caddy dir in:\n%s", strings.Join(cmds, "\n"))
	}
}

func TestSetup_UnknownType(t *testing.T) {
	run := func(cmd string) (string, error) { return "", nil }
	rp := config.ReverseProxyConfig{Type: "unknown", Domain: "x.com"}
	err := Setup(run, rp, config.DeployConfig{}, "linux")
	if err == nil || !strings.Contains(err.Error(), "unsupported proxy type") {
		t.Errorf("expected unsupported proxy type error, got: %v", err)
	}
}

// --- 探测函数测试 ---

func TestDetectNginx_Fallback(t *testing.T) {
	// nginx -V 失败 → fallback 到标准路径
	run := func(cmd string) (string, error) {
		return "", nil // nginx 未安装
	}
	np := detectNginx(run, "linux")
	if np.configDir != "/etc/nginx/sites-available" {
		t.Errorf("expected fallback sites-available, got %s", np.configDir)
	}
	if np.enabledDir != "/etc/nginx/sites-enabled" {
		t.Errorf("expected fallback sites-enabled, got %s", np.enabledDir)
	}
}

func TestDetectNginx_ParseConfPath(t *testing.T) {
	// 模拟 nginx -V 输出
	run := func(cmd string) (string, error) {
		if strings.Contains(cmd, "nginx -V") {
			return `configure arguments: --prefix=/usr/local/nginx --conf-path=/usr/local/nginx/conf/nginx.conf`, nil
		}
		return "", nil
	}
	np := detectNginx(run, "linux")
	if np.confPath != "/usr/local/nginx/conf/nginx.conf" {
		t.Errorf("expected parsed conf-path, got %s", np.confPath)
	}
}

func TestDetectNginx_SitesEnabledMode(t *testing.T) {
	run := func(cmd string) (string, error) {
		if strings.Contains(cmd, "nginx -V") {
			return `configure arguments: --conf-path=/etc/nginx/nginx.conf`, nil
		}
		if strings.Contains(cmd, "cat /etc/nginx/nginx.conf") {
			return `include /etc/nginx/sites-enabled/*;`, nil
		}
		return "", nil
	}
	np := detectNginx(run, "linux")
	if np.enabledDir != "/etc/nginx/sites-enabled" {
		t.Errorf("expected sites-enabled, got %s", np.enabledDir)
	}
	if np.configDir != "/etc/nginx/sites-available" {
		t.Errorf("expected sites-available derived from enabled, got %s", np.configDir)
	}
}

func TestDetectNginx_ConfDMode(t *testing.T) {
	run := func(cmd string) (string, error) {
		if strings.Contains(cmd, "nginx -V") {
			return `configure arguments: --conf-path=/etc/nginx/nginx.conf`, nil
		}
		if strings.Contains(cmd, "cat /etc/nginx/nginx.conf") {
			return `include /etc/nginx/conf.d/*.conf;`, nil
		}
		return "", nil
	}
	np := detectNginx(run, "linux")
	if np.configDir != "/etc/nginx/conf.d" {
		t.Errorf("expected conf.d, got %s", np.configDir)
	}
	// conf.d 模式下 enabledDir == configDir（不使用 symlink）
	if np.enabledDir != np.configDir {
		t.Errorf("conf.d mode: enabledDir should equal configDir, got %s != %s", np.enabledDir, np.configDir)
	}
}

// --- 未安装检查测试 ---

func TestSetup_NginxNotInstalled(t *testing.T) {
	run := func(cmd string) (string, error) {
		if strings.Contains(cmd, "command -v nginx") {
			return "", fmt.Errorf("exit status 1")
		}
		t.Fatalf("unexpected command after nginx not-installed check: %s", cmd)
		return "", nil
	}

	rp := config.ReverseProxyConfig{Type: "nginx", Domain: "api.example.com", BackendPort: 8080}
	err := Setup(run, rp, config.DeployConfig{}, "linux")
	if err == nil || !strings.Contains(err.Error(), "nginx is not installed") {
		t.Errorf("expected 'nginx is not installed' error, got: %v", err)
	}
}

func TestSetup_CaddyNotInstalled(t *testing.T) {
	run := func(cmd string) (string, error) {
		if strings.Contains(cmd, "command -v caddy") {
			return "", fmt.Errorf("exit status 1")
		}
		t.Fatalf("unexpected command after caddy not-installed check: %s", cmd)
		return "", nil
	}

	rp := config.ReverseProxyConfig{Type: "caddy", Domain: "api.example.com", BackendPort: 8080}
	err := Setup(run, rp, config.DeployConfig{}, "linux")
	if err == nil || !strings.Contains(err.Error(), "caddy is not installed") {
		t.Errorf("expected 'caddy is not installed' error, got: %v", err)
	}
}
