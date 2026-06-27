package config

import (
	"fmt"
	"os"
	"regexp"

	"gopkg.in/yaml.v3"
)

var envVarPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// Load 从 YAML 文件加载配置，展开环境变量，执行校验
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	// 先展开环境变量，再解析 YAML
	expandedData, err := expandEnv(string(data))
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Unmarshal([]byte(expandedData), &cfg); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}

	if err := Validate(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// expandEnv 展开字符串中的 ${VAR}，未设置的变量返回 error
func expandEnv(s string) (string, error) {
	var expandErr error
	result := envVarPattern.ReplaceAllStringFunc(s, func(match string) string {
		varName := match[2 : len(match)-1] // 去掉 ${ 和 }
		val, ok := os.LookupEnv(varName)
		if !ok {
			if expandErr == nil {
				expandErr = fmt.Errorf("environment variable %s is not set", varName)
			}
			return match
		}
		return val
	})
	if expandErr != nil {
		return "", expandErr
	}
	return result, nil
}

// Validate 校验配置完整性
func Validate(cfg *Config) error {
	if len(cfg.Projects) == 0 {
		return fmt.Errorf("no projects defined")
	}
	for name, proj := range cfg.Projects {
		if proj.Type == "" {
			return fmt.Errorf("project %s: missing type", name)
		}
		if proj.GitHub.Token == "" && cfg.GitHub.Token == "" && proj.LocalPath == "" {
			return fmt.Errorf("project %s: no github token or local_path set", name)
		}
		if proj.Server == "" {
			return fmt.Errorf("project %s: missing server reference", name)
		}
		if _, ok := cfg.Servers[proj.Server]; !ok {
			return fmt.Errorf("project %s: server %q not found in servers map", name, proj.Server)
		}
		// type+mode 校验
		mode := proj.Deploy.Mode
		switch proj.Type {
		case "vue":
			// vue 无 mode
		case "java":
			if mode != "jar" && mode != "docker" {
				return fmt.Errorf("project %s: java type requires mode 'jar' or 'docker', got %q", name, mode)
			}
		case "python":
			if mode != "docker" && mode != "raw" {
				return fmt.Errorf("project %s: python type requires mode 'docker' or 'raw', got %q", name, mode)
			}
		default:
			return fmt.Errorf("project %s: unknown type %q (expected vue/java/python)", name, proj.Type)
		}
		// Docker 类型必须有 dockerfile + image_name
		if mode == "docker" {
			if proj.Build.Dockerfile == "" {
				return fmt.Errorf("project %s: docker mode requires build.dockerfile", name)
			}
			if proj.Build.ImageName == "" {
				return fmt.Errorf("project %s: docker mode requires build.image_name", name)
			}
		}
		// 反向代理配置校验
		if rp := proj.Deploy.ReverseProxy; rp != nil {
			if rp.Type != "nginx" && rp.Type != "caddy" {
				return fmt.Errorf("project %s: reverse_proxy.type must be 'nginx' or 'caddy', got %q", name, rp.Type)
			}
			if rp.Domain == "" {
				return fmt.Errorf("project %s: reverse_proxy.domain is required", name)
			}
		}
	}
	return nil
}
