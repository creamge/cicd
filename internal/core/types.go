// Package core 定义部署流程的共享类型，避免 deploy 与 deployer 之间的循环依赖。
// deploy（编排器）和 deployer（各类型部署器实现）都依赖 core，core 不依赖任何一方。
package core

import (
	"fmt"
	"time"

	"cicd/internal/config"

	"github.com/fatih/color"
)

// Phase 部署阶段
type Phase string

const (
	PhasePull     Phase = "pull"
	PhaseBuild    Phase = "build"
	PhaseTransfer Phase = "transfer"
	PhaseDeploy   Phase = "deploy"
	PhaseHealth   Phase = "health"
)

// AllPhases 按执行顺序的全部阶段
var AllPhases = []Phase{PhasePull, PhaseBuild, PhaseTransfer, PhaseDeploy, PhaseHealth}

// DeployContext 部署上下文，贯穿全流程
type DeployContext struct {
	Project     config.Project
	Server      config.Server
	ProjectName string
	WorkDir     string // 本地缓存目录（git clone 的位置）
	Artifact    string // 构建产物路径
	RemoteOS    string // 远端操作系统: "linux" 或 "windows"（SSH 连接后由 pipeline 自动探测）
	Log         *StepLogger
	StartTime   time.Time
}

// Options 部署选项（来自 CLI）
type Options struct {
	Project        string
	ConfigPath     string
	DryRun         bool
	SkipPhases     []Phase
	OnlyPhases     []Phase
	Rollback       bool
	RollbackTarget string
}

// StepLogger 带颜色和时间戳的日志
type StepLogger struct {
	ProjectName string
}

// Step 记录一个阶段的结果
func (l *StepLogger) Step(phase Phase, duration time.Duration, msg string) {
	ts := time.Now().Format("15:04:05")
	green := color.New(color.FgGreen)
	green.Printf("[%s] [%s] ✓ %-10s %5.1fs  %s\n", ts, l.ProjectName, phase, duration.Seconds(), msg)
}

// StepFail 记录失败
func (l *StepLogger) StepFail(phase Phase, msg string) {
	ts := time.Now().Format("15:04:05")
	red := color.New(color.FgRed)
	red.Printf("[%s] [%s] ✗ %-10s FAILED  %s\n", ts, l.ProjectName, phase, msg)
}

// Done 记录完成
func (l *StepLogger) Done(total time.Duration) {
	ts := time.Now().Format("15:04:05")
	green := color.New(color.FgGreen)
	green.Printf("[%s] [%s] ✓ %-10s %5.1fs\n", ts, l.ProjectName, "Done", total.Seconds())
}

// Info 普通信息
func (l *StepLogger) Info(msg string) {
	ts := time.Now().Format("15:04:05")
	fmt.Printf("[%s] [%s]   %s\n", ts, l.ProjectName, msg)
}

// Warn 警告
func (l *StepLogger) Warn(msg string) {
	ts := time.Now().Format("15:04:05")
	yellow := color.New(color.FgYellow)
	yellow.Printf("[%s] [%s] ⚠ %s\n", ts, l.ProjectName, msg)
}

// ShouldRun 判断某阶段是否应该执行（基于 skip/only 选项）
func ShouldRun(phase Phase, opts Options) bool {
	// --only 优先级最高
	if len(opts.OnlyPhases) > 0 {
		for _, p := range opts.OnlyPhases {
			if p == phase {
				return true
			}
		}
		return false
	}
	// --skip-* 剔除
	for _, p := range opts.SkipPhases {
		if p == phase {
			return false
		}
	}
	return true
}
