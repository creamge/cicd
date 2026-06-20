package deployer

import (
	"context"
	"fmt"

	"cicd/internal/config"
	"cicd/internal/core"
	"cicd/internal/remote"
)

// Deployer 部署器接口，每种项目类型实现此接口
type Deployer interface {
	// Build 本地构建
	Build(ctx context.Context, dc *core.DeployContext) error

	// Transfer 传输到远端
	Transfer(ctx context.Context, dc *core.DeployContext, ssh *remote.SSHClient) error

	// Deploy 远端部署
	Deploy(ctx context.Context, dc *core.DeployContext, ssh *remote.SSHClient) error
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
