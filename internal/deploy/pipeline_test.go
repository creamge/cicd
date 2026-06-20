package deploy

import (
	"testing"
)

func TestShouldRun_NoSkipNoOnly(t *testing.T) {
	opts := Options{}
	if !ShouldRun(PhasePull, opts) {
		t.Error("should run pull when no skip/only")
	}
	if !ShouldRun(PhaseBuild, opts) {
		t.Error("should run build when no skip/only")
	}
}

func TestShouldRun_SkipBuild(t *testing.T) {
	opts := Options{SkipPhases: []Phase{PhaseBuild}}
	if ShouldRun(PhaseBuild, opts) {
		t.Error("should NOT run build when skipped")
	}
	if !ShouldRun(PhasePull, opts) {
		t.Error("should still run pull")
	}
}

func TestShouldRun_OnlyTransferDeploy(t *testing.T) {
	opts := Options{OnlyPhases: []Phase{PhaseTransfer, PhaseDeploy}}
	if ShouldRun(PhasePull, opts) {
		t.Error("should NOT run pull when only=transfer,deploy")
	}
	if !ShouldRun(PhaseTransfer, opts) {
		t.Error("should run transfer")
	}
	if !ShouldRun(PhaseDeploy, opts) {
		t.Error("should run deploy")
	}
}

func TestShouldRun_OnlyOverridesSkip(t *testing.T) {
	// --only 优先级高于 --skip
	opts := Options{
		OnlyPhases: []Phase{PhaseBuild},
		SkipPhases: []Phase{PhaseBuild}, // 矛盾：同时 skip 和 only
	}
	if !ShouldRun(PhaseBuild, opts) {
		t.Error("only should override skip")
	}
}

func TestSplitComma(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"vue-admin", 1},
		{"a,b", 2},
		{"a,b,c", 3},
		{"", 0},
		{"a,,b", 2},
	}
	for _, tt := range tests {
		got := splitComma(tt.input)
		if len(got) != tt.want {
			t.Errorf("splitComma(%q) = %d parts, want %d", tt.input, len(got), tt.want)
		}
	}
}
