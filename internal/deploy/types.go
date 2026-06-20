// Package deploy 提供部署编排。共享类型定义在 internal/core 以避免与 deployer 循环依赖；
// 此处通过类型别名重新导出，保持调用方（CLI、pipeline）沿用 deploy.XXX 写法。
package deploy

import "cicd/internal/core"

// 重新导出 core 的类型，保持外部调用兼容
type (
	Phase         = core.Phase
	DeployContext = core.DeployContext
	Options       = core.Options
	StepLogger    = core.StepLogger
)

// 阶段常量
const (
	PhasePull     = core.PhasePull
	PhaseBuild    = core.PhaseBuild
	PhaseTransfer = core.PhaseTransfer
	PhaseDeploy   = core.PhaseDeploy
	PhaseHealth   = core.PhaseHealth
)

// AllPhases 按执行顺序的全部阶段
var AllPhases = core.AllPhases

// ShouldRun 判断某阶段是否应该执行
func ShouldRun(phase Phase, opts Options) bool {
	return core.ShouldRun(phase, opts)
}
