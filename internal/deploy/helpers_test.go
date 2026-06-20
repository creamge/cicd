package deploy

import (
	"testing"

	"cicd/internal/config"
	"cicd/internal/core"
	"cicd/internal/deployer"
)

func TestMergeGithub_ProjectOverridesGlobal(t *testing.T) {
	global := config.GitHubConfig{
		Token:         "global-token",
		DefaultBranch: "main",
		Repo:          "global/repo",
	}
	project := config.GitHubConfig{
		Token:  "project-token",
		Branch: "develop",
	}
	result := mergeGithub(global, project)
	if result.Token != "project-token" {
		t.Errorf("project token should override, got %q", result.Token)
	}
	if result.Branch != "develop" {
		t.Errorf("project branch should be set, got %q", result.Branch)
	}
	if result.Repo != "global/repo" {
		t.Errorf("global repo should remain, got %q", result.Repo)
	}
}

func TestMergeGithub_EmptyProjectKeepsGlobal(t *testing.T) {
	global := config.GitHubConfig{Token: "t", DefaultBranch: "main", Repo: "r"}
	project := config.GitHubConfig{}
	result := mergeGithub(global, project)
	if result.Token != "t" {
		t.Errorf("global token should remain, got %q", result.Token)
	}
	if result.Repo != "r" {
		t.Errorf("global repo should remain, got %q", result.Repo)
	}
}

func TestGetBranch(t *testing.T) {
	tests := []struct {
		name     string
		project  config.Project
		github   config.GitHubConfig
		want     string
	}{
		{
			name:   "explicit branch",
			github: config.GitHubConfig{Branch: "feature/x"},
			want:   "feature/x",
		},
		{
			name:   "fallback to default_branch",
			github: config.GitHubConfig{DefaultBranch: "master"},
			want:   "master",
		},
		{
			name: "fallback to main",
			want: "main",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := getBranch(tt.project, tt.github)
			if got != tt.want {
				t.Errorf("getBranch() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetDeployerName(t *testing.T) {
	tests := []struct {
		name    string
		project config.Project
		want    string
	}{
		{"vue", config.Project{Type: "vue"}, "vue_static"},
		{"java jar", config.Project{Type: "java", Deploy: config.DeployConfig{Mode: "jar"}}, "java_jar"},
		{"java docker", config.Project{Type: "java", Deploy: config.DeployConfig{Mode: "docker"}}, "java_docker"},
		{"python docker", config.Project{Type: "python", Deploy: config.DeployConfig{Mode: "docker"}}, "python_docker"},
		{"python raw", config.Project{Type: "python", Deploy: config.DeployConfig{Mode: "raw"}}, "python_raw"},
		{"unknown", config.Project{Type: "rust"}, "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := getDeployerName(tt.project)
			if got != tt.want {
				t.Errorf("getDeployerName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFillHistoryRecord_Docker(t *testing.T) {
	project := config.Project{
		Type:   "java",
		Deploy: config.DeployConfig{Mode: "docker"},
		Build:  config.BuildConfig{ImageName: "api:v1"},
	}
	rec := deployer.HistoryRecord{}
	fillHistoryRecord(&rec, project, &core.DeployContext{})
	if rec.Image != "api:v1" {
		t.Errorf("docker record should set Image, got %q", rec.Image)
	}
	if rec.Artifact != "" {
		t.Errorf("docker record should not set Artifact, got %q", rec.Artifact)
	}
}

func TestFillHistoryRecord_Jar(t *testing.T) {
	project := config.Project{
		Type:   "java",
		Deploy: config.DeployConfig{Mode: "jar"},
		Build:  config.BuildConfig{ArtifactFile: "target/api.jar"},
	}
	rec := deployer.HistoryRecord{}
	fillHistoryRecord(&rec, project, &core.DeployContext{})
	if rec.Artifact != "target/api.jar" {
		t.Errorf("jar record should set Artifact, got %q", rec.Artifact)
	}
	if rec.Image != "" {
		t.Errorf("jar record should not set Image, got %q", rec.Image)
	}
}

func TestFillHistoryRecord_VueStatic(t *testing.T) {
	project := config.Project{
		Type:  "vue",
		Build: config.BuildConfig{ArtifactDir: "dist"},
	}
	rec := deployer.HistoryRecord{}
	fillHistoryRecord(&rec, project, &core.DeployContext{})
	if rec.Artifact != "dist" {
		t.Errorf("vue record should set Artifact=dist, got %q", rec.Artifact)
	}
}

func TestFillHistoryRecord_PythonRaw(t *testing.T) {
	project := config.Project{Type: "python", Deploy: config.DeployConfig{Mode: "raw"}}
	rec := deployer.HistoryRecord{}
	dc := &core.DeployContext{ProjectName: "my-bot"}
	fillHistoryRecord(&rec, project, dc)
	if rec.Artifact != "my-bot" {
		t.Errorf("python raw should set Artifact=project name, got %q", rec.Artifact)
	}
}
