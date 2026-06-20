package deploy

import (
	"context"
	"fmt"
	"time"

	"cicd/internal/config"
	"cicd/internal/deployer"
	"cicd/internal/health"
	"cicd/internal/remote"
	"cicd/internal/source"
)

// Run 执行部署流程。
// 批量部署（逗号分隔多项目）采用 fail-fast：任一项目失败立即返回，后续项目不再执行。
// 如需"失败继续 + 末尾汇总"，可在 Options 增设 ContinueOnError（未来扩展）。
func Run(cfg *config.Config, opts Options) error {
	projectNames := splitComma(opts.Project)
	for _, projName := range projectNames {
		if err := runSingleProject(cfg, opts, projName); err != nil {
			return fmt.Errorf("project %s: %w", projName, err)
		}
	}
	return nil
}

func runSingleProject(cfg *config.Config, opts Options, projName string) error {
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
	dep, err := deployer.New(project)
	if err != nil {
		return fmt.Errorf("create deployer: %w", err)
	}

	ctx := context.Background()

	// 阶段 1: Pull
	var commitSha string
	if ShouldRun(PhasePull, opts) {
		start := time.Now()
		logger.Info("pulling code...")
		if opts.DryRun {
			logger.Step(PhasePull, time.Since(start), fmt.Sprintf("[dry-run] would pull %s@%s", githubCfg.Repo, githubCfg.DefaultBranch))
		} else {
			workDir, sha, err := source.Pull(projName, githubCfg, githubCfg.Repo, getBranch(project, githubCfg))
			if err != nil {
				logger.StepFail(PhasePull, err.Error())
				return err
			}
			dc.WorkDir = workDir
			commitSha = sha
			logger.Step(PhasePull, time.Since(start), fmt.Sprintf("cloned %s@%s (%s)", githubCfg.Repo, getBranch(project, githubCfg), commitSha))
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
		var ssh *remote.SSHClient
		// dry-run 模式下不建立真实 SSH 连接，仅打印将要执行的操作
		if !opts.DryRun {
			c, err := remote.NewClient(server)
			if err != nil {
				return fmt.Errorf("ssh connect: %w", err)
			}
			defer c.Close()
			ssh = c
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
			if err := health.Check(ctx, *project.HealthCheck); err != nil {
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
		if err := deployer.AppendHistory(projName, record); err != nil {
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
