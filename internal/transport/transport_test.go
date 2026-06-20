package transport

import (
	"testing"
)

// 注：UploadFile/UploadDir 的真实 SFTP 传输依赖远端 server，
// 由 Task 22 的 testcontainers 集成测试覆盖（起 sshd 容器真实上传并校验落盘内容）。
// 此处仅单测可纯函数化的远端路径拼接逻辑。

func TestRemoteJoin(t *testing.T) {
	tests := []struct {
		parts []string
		want  string
	}{
		{[]string{"/opt/apps", "web"}, "/opt/apps/web"},
		{[]string{"/opt/apps", "web", "index.html"}, "/opt/apps/web/index.html"},
		{[]string{"/opt/apps/", "web"}, "/opt/apps/web"}, // 去除多余分隔符
	}
	for _, tt := range tests {
		got := remoteJoin(tt.parts...)
		if got != tt.want {
			t.Errorf("remoteJoin(%v) = %q, want %q", tt.parts, got, tt.want)
		}
	}
}
