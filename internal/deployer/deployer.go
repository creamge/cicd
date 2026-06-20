package deployer

import (
	"context"
	"fmt"

	"cicd/internal/config"
	"cicd/internal/core"
	"cicd/internal/remote"
)

// Host 是 deployer 执行远端操作所需的能力契约。
// 组合了命令执行（CommandRunner）和连接提供（SSHConnProvider）。
// *remote.SSHClient 自动满足；测试可用 remote.MockRunner 配合自定义实现替代。
// 所有 deployer 依赖此接口而非具体 *SSHClient，从而与网络 I/O 解耦、可注入 mock。
type Host interface {
	remote.CommandRunner
	remote.SSHConnProvider
}

// Deployer 部署器接口，每种项目类型实现此接口。
// Transfer/Deploy 接收 Host 接口而非 *remote.SSHClient，使 deployer 可脱离真实 SSH 测试。
type Deployer interface {
	// Build 本地构建
	Build(ctx context.Context, dc *core.DeployContext) error

	// Transfer 传输到远端
	Transfer(ctx context.Context, dc *core.DeployContext, ssh Host) error

	// Deploy 远端部署
	Deploy(ctx context.Context, dc *core.DeployContext, ssh Host) error
}

// New 根据 type+mode 创建对应的 Deployer
func New(project config.Project) (Deployer, error) {
	switch project.Type {
	case "vue":
		return &VueStatic{project: project}, nil
	case "java":
		switch project.Deploy.Mode {
		case "jar":
			return &JavaJar{project: project}, nil
		case "docker":
			return &JavaDocker{project: project}, nil
		default:
			return nil, fmt.Errorf("java deployer: unknown mode %q", project.Deploy.Mode)
		}
	case "python":
		switch project.Deploy.Mode {
		case "docker":
			return &PythonDocker{project: project}, nil
		case "raw":
			return &PythonRaw{project: project}, nil
		default:
			return nil, fmt.Errorf("python deployer: unknown mode %q", project.Deploy.Mode)
		}
	default:
		return nil, fmt.Errorf("unknown project type %q", project.Type)
	}
}
