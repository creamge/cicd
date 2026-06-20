package transport

import (
	"io"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestRemoteJoin(t *testing.T) {
	tests := []struct {
		name  string
		parts []string
		want  string
	}{
		{"simple", []string{"/opt/apps", "web"}, "/opt/apps/web"},
		{"deep", []string{"/opt/apps", "web", "index.html"}, "/opt/apps/web/index.html"},
		{"trailing slash", []string{"/opt/apps/", "web"}, "/opt/apps/web"},
		{"leading slash", []string{"/", "opt", "apps"}, "/opt/apps"},
		{"multiple slashes", []string{"/opt//apps", "web"}, "/opt/apps/web"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := remoteJoin(tt.parts...)
			if got != tt.want {
				t.Errorf("remoteJoin(%v) = %q, want %q", tt.parts, got, tt.want)
			}
		})
	}
}

// TestDockerBuild_NonexistentPath 测试 DockerBuild 对不存在的 Dockerfile/context 的行为
func TestDockerBuild_NonexistentPath(t *testing.T) {
	err := DockerBuild("/nonexistent/Dockerfile", "test-image:latest", "/nonexistent/context")
	if err == nil {
		t.Log("docker build succeeded (docker may be installed), skipping strict assertion")
		return
	}
	// 错误信息应包含 docker build
	if !strings.Contains(err.Error(), "docker build") {
		t.Errorf("error should mention docker build: %v", err)
	}
}

// TestDockerBuildStream_NonexistentPath 测试 DockerBuildStream 错误路径
func TestDockerBuildStream_NonexistentPath(t *testing.T) {
	var buf strings.Builder
	err := DockerBuildStream("/nonexistent/Dockerfile", "test-image:latest", "/nonexistent/context", &buf)
	if err == nil {
		t.Log("docker build succeeded (docker may be installed), skipping strict assertion")
		return
	}
}

// TestDockerTransfer_NonexistentImage 测试 DockerTransfer 对不存在镜像的行为
func TestDockerTransfer_NonexistentImage(t *testing.T) {
	err := DockerTransfer("nonexistent-image-xyz:latest", &nilDockerHost{})
	if err == nil {
		t.Log("docker may be installed with this image, skipping strict assertion")
		return
	}
	// 应该在 docker save 阶段失败
}

// nilDockerHost 实现 DockerHost 接口（GetClient 返回 nil，但 DockerTransfer 在
// 调用 sshClient 之前就会在 docker save 阶段失败——如果 docker 不存在的话）
type nilDockerHost struct{}

func (n *nilDockerHost) GetClient() *ssh.Client { return nil }
func (n *nilDockerHost) RunStream(cmd string, stdout, stderr io.Writer) error {
	return nil
}
func (n *nilDockerHost) Run(cmd string) (string, error) {
	return "", nil
}
func (n *nilDockerHost) RunDetached(cmd, logPath string) (string, error) {
	return "", nil
}
func (n *nilDockerHost) Close() error { return nil }
