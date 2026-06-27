package proxy

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"cicd/internal/remoteops"
)

// nginxPath 探测到的 nginx 配置路径信息
type nginxPath struct {
	confPath   string // --conf-path 指明的完整路径，如 /etc/nginx/nginx.conf
	configDir  string // 写入新配置的目录
	enabledDir string // 启用目录（conf.d 模式时与 configDir 相同；sites-enabled 模式时为空表示不用 symlink）
}

// detectNginx 通过 SSH 探测远端 nginx 配置目录。
// 优先使用 nginx -V 解析 --conf-path 和 --prefix，再扫描主配置的 include 指令。
// 探测不到时 fallback 到标准路径。
func detectNginx(run RunFunc, osType string) nginxPath {
	rs := remoteops.New(osType, run)

	np := nginxPath{}
	if rs.IsLinux() {
		np.confPath = "/etc/nginx/nginx.conf"
		np.configDir = "/etc/nginx/sites-available"
		np.enabledDir = "/etc/nginx/sites-enabled"
	} else {
		np.confPath = `C:\nginx\conf\nginx.conf`
		np.configDir = `C:\nginx\conf\sites-available`
		np.enabledDir = `C:\nginx\conf\sites-enabled`
	}

	// 1. 检查 nginx 是否安装
	if !rs.CheckCommandExists("nginx") {
		return np // fallback
	}

	// 2. 获取 nginx 编译信息
	out, err := run("nginx -V 2>&1")
	if err != nil {
		return np // fallback
	}

	// 3. 解析 --conf-path（如 /etc/nginx/nginx.conf）
	reConf := regexp.MustCompile(`--conf-path=(\S+)`)
	if m := reConf.FindStringSubmatch(out); m != nil {
		np.confPath = m[1]
	}

	// 4. 从 conf-path 推导 prefix
	rePrefix := regexp.MustCompile(`--prefix=(\S+)`)
	if m := rePrefix.FindStringSubmatch(out); m == nil {
		np.configDir = path.Dir(np.confPath)
	}

	// 5. 读取主配置文件，查找 include 指令以确定配置文件落点
	confOut, err := run(fmt.Sprintf("cat %s 2>/dev/null", np.confPath))
	if err == nil && confOut != "" {
		reInclude := regexp.MustCompile(`(?m)^\s*include\s+(\S+)\s*;`)
		for _, m := range reInclude.FindAllStringSubmatch(confOut, -1) {
			pattern := m[1]
			if !strings.HasPrefix(pattern, "/") {
				continue
			}

			dir := path.Dir(pattern)
			if strings.Contains(dir, "sites-enabled") {
				np.enabledDir = dir
				avail := strings.Replace(dir, "sites-enabled", "sites-available", 1)
				if avail != dir {
					np.configDir = avail
				}
				break
			}
			if strings.Contains(dir, "conf.d") {
				np.configDir = dir
				np.enabledDir = dir
				break
			}
		}
	}

	// 6. 如果 configDir 没有被 include 指令更新，尝试默认推测
	if np.configDir == path.Dir(np.confPath) {
		np.configDir = path.Join(path.Dir(np.confPath), "sites-available")
		np.enabledDir = path.Join(path.Dir(np.confPath), "sites-enabled")
	}

	return np
}

// checkNginxInstalled 检查远端是否安装 nginx，未安装返回明确错误。
func checkNginxInstalled(run RunFunc, osType string) error {
	rs := remoteops.New(osType, run)
	if !rs.CheckCommandExists("nginx") {
		return fmt.Errorf("nginx is not installed on the remote server; please install it first (apt install nginx / yum install nginx)")
	}
	return nil
}

// checkCaddyInstalled 检查远端是否安装 caddy，未安装返回明确错误。
func checkCaddyInstalled(run RunFunc, osType string) error {
	rs := remoteops.New(osType, run)
	if !rs.CheckCommandExists("caddy") {
		return fmt.Errorf("caddy is not installed on the remote server; please install it first (https://caddyserver.com/docs/install)")
	}
	return nil
}
