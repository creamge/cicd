package deploy

import (
	"context"
	"fmt"
	"time"

	"cicd/internal/config"
	"cicd/internal/deployer"
	"cicd/internal/health"
	"cicd/internal/proxy"
	"cicd/internal/remote"
	"cicd/internal/source"
)

// PullFunc 是 source.Pull 的函数签名（抽象出来便于测试注入）。
type PullFunc func(projectName string, githubCfg config.GitHubConfig, repo, branch string) (workDir, commitSha string, err error)

// SSHFactory 创建 deployer.Host（远端执行能力）。
// 返回接口而非 *remote.SSHClient，让 pipeline 依赖抽象。
type SSHFactory func(server config.Server) (deployer.Host, error)

// HealthChecker 是 health.Check 的函数签名。
type HealthChecker func(ctx context.Context, hc config.HealthConfig) error

// Deps 封装 pipeline 的外部依赖。零值时使用生产实现。
// 测试时可通过 WithDeps 注入 mock，避免真实网络/Git/SSH 调用。
type Deps struct {
	Pull       PullFunc       // 默认 source.Pull
	NewSSH     SSHFactory     // 默认包装 remote.NewClient
	Health     HealthChecker  // 默认 health.Check
	NewDeployer func(config.Project) (deployer.Deployer, error) // 默认 deployer.New
	// History 写入，默认 deployer.AppendHistory
	AppendHistory func(project string, record deployer.HistoryRecord) error
}

// defaultDeps 返回使用真实实现（生产环境）的 Deps。
func defaultDeps() Deps {
	return Deps{
		Pull:   source.Pull,
		NewSSH: newSSHHost,
		Health: health.Check,
		NewDeployer: func(p config.Project) (deployer.Deployer, error) {
			return deployer.New(p)
		},
		AppendHistory: deployer.AppendHistory,
	}
}

// newSSHHost 是生产 SSH 工厂：建立真实 SSH 连接，返回满足 deployer.Host 的 *remote.SSHClient。
func newSSHHost(server config.Server) (deployer.Host, error) {
	return remote.NewClient(server)
}

// Run 执行部署流程。
// 批量部署（逗号分隔多项目）采用 fail-fast：任一项目失败立即返回，后续项目不再执行。
// 如需"失败继续 + 末尾汇总"，可在 Options 增设 ContinueOnError（未来扩展）。
func Run(cfg *config.Config, opts Options) error {
	return RunWithDeps(cfg, opts, defaultDeps())
}

// RunWithDeps 使用指定的依赖执行部署。测试入口。
func RunWithDeps(cfg *config.Config, opts Options, deps Deps) error {
	projectNames := splitComma(opts.Project)
	for _, projName := range projectNames {
		if err := runSingleProject(cfg, opts, projName, deps); err != nil {
			return fmt.Errorf("project %s: %w", projName, err)
		}
	}
	return nil
}

func runSingleProject(cfg *config.Config, opts Options, projName string, deps Deps) error {
	project, ok := cfg.Projects[projName]
	if !ok {
		return fmt.Errorf("project %q not found in config", projName)
	}
	server, ok := cfg.Servers[project.Server]
	if !ok {
		return fmt.Errorf("server %q not found", project.Server)
	}

	// 合并 GitHub 配置：项目级覆盖全局
	githubCfg := mergeGithub(cfg.GitHub, project.GitHub)

	logger := &StepLogger{ProjectName: projName}
	dc := &DeployContext{
		Project:     project,
		Server:      server,
		ProjectName: projName,
		Log:         logger,
		StartTime:   time.Now(),
	}

	// 回滚模式
	if opts.Rollback {
		return deployer.Rollback(projName, opts.RollbackTarget, project, server)
	}

	// 创建 deployer
	dep, err := deps.NewDeployer(project)
	if err != nil {
		return fmt.Errorf("create deployer: %w", err)
	}

	ctx := context.Background()

	// 阶段 1: Pull
	var commitSha string
	if ShouldRun(PhasePull, opts) {
		start := time.Now()
		if project.LocalPath != "" {
			// 本地项目：直接解析路径，跳过 git clone
			logger.Info("using local path...")
			if opts.DryRun {
				logger.Step(PhasePull, time.Since(start), fmt.Sprintf("[dry-run] would use local path: %s", project.LocalPath))
			} else {
				workDir, err := source.LocalWorkDir(project.LocalPath)
				if err != nil {
					logger.StepFail(PhasePull, err.Error())
					return err
				}
				dc.WorkDir = workDir
				logger.Step(PhasePull, time.Since(start), fmt.Sprintf("using local path: %s", workDir))
			}
		} else {
			logger.Info("pulling code...")
			if opts.DryRun {
				logger.Step(PhasePull, time.Since(start), fmt.Sprintf("[dry-run] would pull %s@%s", githubCfg.Repo, githubCfg.DefaultBranch))
			} else {
				workDir, sha, err := deps.Pull(projName, githubCfg, githubCfg.Repo, getBranch(project, githubCfg))
				if err != nil {
					logger.StepFail(PhasePull, err.Error())
					return err
				}
				dc.WorkDir = workDir
				commitSha = sha
				logger.Step(PhasePull, time.Since(start), fmt.Sprintf("cloned %s@%s (%s)", githubCfg.Repo, getBranch(project, githubCfg), commitSha))
			}
		}
	}

	// 阶段 2: Build
	if ShouldRun(PhaseBuild, opts) {
		start := time.Now()
		if opts.DryRun {
			logger.Step(PhaseBuild, time.Since(start), fmt.Sprintf("[dry-run] would run: %s", project.Build.Command))
		} else {
			if err := dep.Build(ctx, dc); err != nil {
				logger.StepFail(PhaseBuild, err.Error())
				return err
			}
			logger.Step(PhaseBuild, time.Since(start), "build completed")
		}
	}

	// 阶段 3 & 4: Transfer + Deploy（需要 SSH 连接）
	if ShouldRun(PhaseTransfer, opts) || ShouldRun(PhaseDeploy, opts) {
		var ssh deployer.Host
		// dry-run 模式下不建立真实 SSH 连接，仅打印将要执行的操作
		if !opts.DryRun {
			h, err := deps.NewSSH(server)
			if err != nil {
				return fmt.Errorf("ssh connect: %w", err)
			}
			defer h.Close()
			ssh = h

			// 探测远端 OS
			dc.RemoteOS = remote.DetectOS(ssh.Run)
			logger.Info(fmt.Sprintf("remote OS: %s", dc.RemoteOS))
		}

		// Transfer
		if ShouldRun(PhaseTransfer, opts) {
			start := time.Now()
			if opts.DryRun {
				logger.Step(PhaseTransfer, time.Since(start), "[dry-run] would transfer files")
			} else {
				if err := dep.Transfer(ctx, dc, ssh); err != nil {
					logger.StepFail(PhaseTransfer, err.Error())
					return err
				}
				logger.Step(PhaseTransfer, time.Since(start), "transfer completed")
			}
		}

		// Deploy
		if ShouldRun(PhaseDeploy, opts) {
			start := time.Now()
			if opts.DryRun {
				logger.Step(PhaseDeploy, time.Since(start), "[dry-run] would deploy")
			} else {
				if err := dep.Deploy(ctx, dc, ssh); err != nil {
					logger.StepFail(PhaseDeploy, err.Error())
					return err
				}
				// 反向代理 / 静态站点配置
				if rp := project.Deploy.ReverseProxy; rp != nil {
					proxStart := time.Now()
					proxyType := rp.Type
					logger.Info(fmt.Sprintf("configuring %s proxy for %s...", proxyType, rp.Domain))
					if err := proxy.Setup(ssh.Run, *rp, project.Deploy, dc.RemoteOS); err != nil {
						// required 默认 true：失败终止部署；显式设为 false 则仅警告
						if rp.Required != nil && !*rp.Required {
							logger.Warn(fmt.Sprintf("proxy setup failed (non-required): %v", err))
						} else {
							logger.StepFail(PhaseDeploy, fmt.Sprintf("proxy setup failed: %v", err))
							return fmt.Errorf("proxy setup: %w", err)
						}
					} else {
						logger.Info(fmt.Sprintf("%s proxy configured for %s (%.1fs)", proxyType, rp.Domain, time.Since(proxStart).Seconds()))
					}
				}
				logger.Step(PhaseDeploy, time.Since(start), "deploy completed")
			}
		}
	}

	// 阶段 5: Health
	if ShouldRun(PhaseHealth, opts) && project.HealthCheck != nil {
		start := time.Now()
		if opts.DryRun {
			logger.Step(PhaseHealth, time.Since(start), "[dry-run] would check health")
		} else {
			if err := deps.Health(ctx, *project.HealthCheck); err != nil {
				logger.StepFail(PhaseHealth, err.Error())
				logger.Warn("health check failed — you can rollback with --rollback")
				return err
			}
			logger.Step(PhaseHealth, time.Since(start), "health check passed")
		}
	}

	// 记录历史
	if !opts.DryRun && !opts.Rollback {
		deployerName := getDeployerName(project)
		record := deployer.HistoryRecord{
			Commit:   commitSha,
			Deployer: deployerName,
			Status:   "success",
		}
		// 填充 image 或 artifact
		fillHistoryRecord(&record, project, dc)
		if err := deps.AppendHistory(projName, record); err != nil {
			logger.Warn(fmt.Sprintf("failed to write history: %v", err))
		}
	}

	logger.Done(time.Since(dc.StartTime))
	return nil
}

func mergeGithub(global, project config.GitHubConfig) config.GitHubConfig {
	result := global
	if project.Token != "" {
		result.Token = project.Token
	}
	if project.DefaultBranch != "" {
		result.DefaultBranch = project.DefaultBranch
	}
	if project.Repo != "" {
		result.Repo = project.Repo
	}
	if project.Branch != "" {
		result.Branch = project.Branch
	}
	if project.UseSystemGit {
		result.UseSystemGit = true
	}
	return result
}

func getBranch(project config.Project, githubCfg config.GitHubConfig) string {
	if githubCfg.Branch != "" {
		return githubCfg.Branch
	}
	if githubCfg.DefaultBranch != "" {
		return githubCfg.DefaultBranch
	}
	return "main"
}

func getDeployerName(project config.Project) string {
	switch project.Type {
	case "vue":
		return "vue_static"
	case "java":
		if project.Deploy.Mode == "docker" {
			return "java_docker"
		}
		return "java_jar"
	case "python":
		if project.Deploy.Mode == "docker" {
			return "python_docker"
		}
		return "python_raw"
	}
	return "unknown"
}

func fillHistoryRecord(record *deployer.HistoryRecord, project config.Project, dc *DeployContext) {
	switch getDeployerName(project) {
	case "java_docker", "python_docker":
		record.Image = project.Build.ImageName
	case "java_jar":
		record.Artifact = project.Build.ArtifactFile
	case "vue_static":
		record.Artifact = project.Build.ArtifactDir
	case "python_raw":
		record.Artifact = dc.ProjectName
	}
}

func splitComma(s string) []string {
	var parts []string
	current := ""
	for _, ch := range s {
		if ch == ',' {
			if current != "" {
				parts = append(parts, current)
			}
			current = ""
		} else {
			current += string(ch)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}
