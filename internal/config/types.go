package config

import (
	"fmt"
	"time"
)

// Config 根配置
type Config struct {
	GitHub   GitHubConfig       `yaml:"github"`
	Servers  map[string]Server  `yaml:"servers"`
	Projects map[string]Project `yaml:"projects"`
}

// GitHubConfig GitHub 全局配置（可被项目级覆盖）。
// Repo / Branch 通常仅项目级使用，全局段可不填。
type GitHubConfig struct {
	Token         string `yaml:"token"`
	DefaultBranch string `yaml:"default_branch"`
	UseSystemGit  bool   `yaml:"use_system_git"`
	Repo          string `yaml:"repo"`
	Branch        string `yaml:"branch"`
}

// Server 远程服务器
type Server struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	SSHKey   string `yaml:"ssh_key"`
	Password string `yaml:"password"`
	WorkDir  string `yaml:"work_dir"`
}

// Project 项目定义
type Project struct {
	Type        string        `yaml:"type"`
	GitHub      GitHubConfig  `yaml:"github"`
	LocalPath   string        `yaml:"local_path"`   // 本地项目路径（与 github 二选一）
	Build       BuildConfig   `yaml:"build"`
	Server      string        `yaml:"server"`
	Deploy      DeployConfig  `yaml:"deploy"`
	HealthCheck *HealthConfig `yaml:"health_check,omitempty"`
}

// BuildConfig 构建配置
type BuildConfig struct {
	Command      string `yaml:"command"`
	ArtifactDir  string `yaml:"artifact_dir"`
	ArtifactFile string `yaml:"artifact_file"`
	Dockerfile   string `yaml:"dockerfile"`
	ImageName    string `yaml:"image_name"`
}

// DeployConfig 部署配置
type DeployConfig struct {
	Mode           string              `yaml:"mode"`
	TargetDir      string              `yaml:"target_dir"`
	NginxReload    bool                `yaml:"nginx_reload"`
	NginxReloadCmd string              `yaml:"nginx_reload_cmd"` // 自定义 reload 命令，默认 "nginx -s reload"（常需 sudo，见 docs/usage.md）
	StartCmd       string              `yaml:"start_cmd"`
	StopCmd        string              `yaml:"stop_cmd"`
	ContainerName  string              `yaml:"container_name"`
	Ports          []string            `yaml:"ports"`
	Env            []string            `yaml:"env"`
	ReverseProxy   *ReverseProxyConfig `yaml:"reverse_proxy,omitempty"` // 自动配置 Nginx/Caddy 反向代理或静态站点
}

// ReverseProxyConfig 反向代理 / 静态站点配置
type ReverseProxyConfig struct {
	Type        string `yaml:"type"`         // "nginx" 或 "caddy"
	Domain      string `yaml:"domain"`       // 域名（server_name）
	BackendPort int    `yaml:"backend_port"` // 后端端口（>0 = 反向代理；0/省略 = 静态站点）
	ConfigDir   string `yaml:"config_dir"`   // 可选：自定义远端配置目录（覆盖自动探测）
	Required    *bool  `yaml:"required"`     // nil/false = 仅警告继续；true = 失败终止部署（默认 true）
}

// Duration 包装 time.Duration，使其能从 YAML 的 "30s"/"2m"/"1h" 等字符串解析。
// yaml.v3 不会把 "30s" 自动解析成 time.Duration，必须自定义 UnmarshalYAML。
type Duration time.Duration

// UnmarshalYAML 将 "30s" 这类字符串解析为 Duration
func (d *Duration) UnmarshalYAML(unmarshal func(interface{}) error) error {
	var s string
	if err := unmarshal(&s); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("parse duration %q: %w", s, err)
	}
	*d = Duration(parsed)
	return nil
}

// HealthConfig 健康检查配置
type HealthConfig struct {
	Type         string   `yaml:"type"`
	URL          string   `yaml:"url"`
	InitialDelay Duration `yaml:"initial_delay"`
	Interval     Duration `yaml:"interval"`
	Timeout      Duration `yaml:"timeout"`
	Retries      int      `yaml:"retries"`
}
