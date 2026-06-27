package cli

import (
	"fmt"
	"os"
	"strings"

	"cicd/internal/config"
	"cicd/internal/deploy"

	"github.com/spf13/cobra"
)

var (
	configPath  string
	projectName string
	dryRun      bool
	skipPhases  []string
	onlyPhases  []string
	rollback    bool
	rollbackTo  string
)

var rootCmd = &cobra.Command{
	Use:   "deploy",
	Short: "本地自动化部署工具",
	Long:  "从 GitHub 拉取代码 → 本地构建 → 传输 → 部署 → 健康检查",
	Run: func(cmd *cobra.Command, args []string) {
		if projectName == "" {
			cmd.Help()
			os.Exit(1)
		}
		runDeploy()
	},
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "列出所有已注册项目",
	Run: func(cmd *cobra.Command, args []string) {
		listProjects()
	},
}

func init() {
	// PersistentFlags 会被所有子命令继承（如 list --config）
	rootCmd.PersistentFlags().StringVarP(&configPath, "config", "c", "./deploy.yaml", "配置文件路径")
	rootCmd.Flags().StringVarP(&projectName, "project", "p", "", "项目名（逗号分隔批量部署）")
	rootCmd.Flags().BoolVar(&dryRun, "dry-run", false, "预览不执行")
	rootCmd.Flags().StringSliceVar(&skipPhases, "skip", []string{}, "跳过阶段（pull/build/transfer/deploy/health）")
	rootCmd.Flags().StringSliceVar(&onlyPhases, "only", []string{}, "只执行指定阶段")
	rootCmd.Flags().BoolVar(&rollback, "rollback", false, "回滚到上一版本")
	rootCmd.Flags().StringVar(&rollbackTo, "to", "", "回滚到指定 commit 或历史序号")
	rootCmd.AddCommand(listCmd)
}

// Execute 执行 CLI
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runDeploy() {
	// 加载配置
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "配置错误: %v\n", err)
		os.Exit(1)
	}

	// 解析 skip/only phases
	var skipPhs []deploy.Phase
	for _, s := range skipPhases {
		skipPhs = append(skipPhs, deploy.Phase(strings.TrimSpace(s)))
	}
	var onlyPhs []deploy.Phase
	for _, s := range onlyPhases {
		onlyPhs = append(onlyPhs, deploy.Phase(strings.TrimSpace(s)))
	}

	// --only 与 --skip 同时出现时，--only 优先，打印 warning
	if len(onlyPhs) > 0 && len(skipPhs) > 0 {
		fmt.Fprintf(os.Stderr, "⚠ --only 和 --skip 同时指定，--only 优先，--skip 被忽略\n")
	}

	opts := deploy.Options{
		Project:        projectName,
		ConfigPath:     configPath,
		DryRun:         dryRun,
		SkipPhases:     skipPhs,
		OnlyPhases:     onlyPhs,
		Rollback:       rollback,
		RollbackTarget: rollbackTo,
	}

	if err := deploy.Run(cfg, opts); err != nil {
		fmt.Fprintf(os.Stderr, "✗ 部署失败: %v\n", err)
		os.Exit(1)
	}
}

func listProjects() {
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "配置错误: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("已注册项目 (%d):\n", len(cfg.Projects))
	for name, proj := range cfg.Projects {
		mode := proj.Deploy.Mode
		if mode == "" {
			mode = "static"
		}
		sourceInfo := ""
		if proj.LocalPath != "" {
			sourceInfo = fmt.Sprintf(" local=%s", proj.LocalPath)
		}
		fmt.Printf("  %-20s type=%-8s mode=%-8s server=%s%s\n", name, proj.Type, mode, proj.Server, sourceInfo)
	}
}
