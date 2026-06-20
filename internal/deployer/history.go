package deployer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"cicd/internal/config"
	"cicd/internal/remote"
)

// HistoryRecord 部署历史记录
type HistoryRecord struct {
	Time     string `json:"time"`
	Commit   string `json:"commit"`
	Image    string `json:"image"`
	Artifact string `json:"artifact"`
	Status   string `json:"status"`
	Deployer string `json:"deployer"`
}

func historyPath(projectName string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".deploy-cache", projectName, "history.jsonl"), nil
}

// AppendHistory 追加一条历史记录
func AppendHistory(projectName string, record HistoryRecord) error {
	path, err := historyPath(projectName)
	if err != nil {
		return err
	}

	// 确保目录存在
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("mkdir history dir: %w", err)
	}

	if record.Time == "" {
		record.Time = time.Now().Format(time.RFC3339)
	}

	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("marshal history record: %w", err)
	}

	// 追加写入
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open history file: %w", err)
	}
	defer f.Close()

	if _, err := f.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write history: %w", err)
	}

	// 保留策略：只保留最近 10 条
	return trimHistory(path, 10)
}

// ReadHistory 读取全部历史记录（按时间正序）
func ReadHistory(projectName string) ([]HistoryRecord, error) {
	path, err := historyPath(projectName)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []HistoryRecord{}, nil
		}
		return nil, fmt.Errorf("read history: %w", err)
	}

	var records []HistoryRecord
	lines := splitLines(string(data))
	for _, line := range lines {
		if line == "" {
			continue
		}
		var rec HistoryRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue // 跳过损坏行
		}
		records = append(records, rec)
	}
	return records, nil
}

// Rollback 执行回滚
func Rollback(projectName, target string, project config.Project, server config.Server) error {
	return RollbackWithHost(projectName, target, project, server, func(s config.Server) (Host, error) {
		return remote.NewClient(s)
	})
}

// RollbackWithHost 使用注入的 SSH 工厂执行回滚。
// 测试入口：注入 mock Host 避免真实 SSH 连接。
func RollbackWithHost(projectName, target string, project config.Project, server config.Server, newSSH func(config.Server) (Host, error)) error {
	records, err := ReadHistory(projectName)
	if err != nil {
		return fmt.Errorf("read history for rollback: %w", err)
	}
	if len(records) == 0 {
		return fmt.Errorf("no history records for project %s", projectName)
	}

	var targetRecord HistoryRecord
	if target == "" {
		// 回滚到"上一个版本"：history 最新一条是当前线上版本，需取倒数第二条
		if len(records) < 2 {
			return fmt.Errorf("no previous version to rollback (history has %d record(s))", len(records))
		}
		targetRecord = records[len(records)-2]
	} else {
		// 按 commit 或 index 查找
		found := false
		for i, rec := range records {
			if rec.Commit == target || fmt.Sprintf("%d", i) == target {
				targetRecord = rec
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("rollback target %q not found in history", target)
		}
	}

	// 根据 deployer 类型执行回滚
	ssh, err := newSSH(server)
	if err != nil {
		return err
	}
	defer ssh.Close()

	switch targetRecord.Deployer {
	case "java_docker", "python_docker":
		// Docker: 重新 run 旧镜像
		containerName := project.Deploy.ContainerName
		qName := remote.ShellSingleQuote(containerName)
		ssh.Run(fmt.Sprintf("docker stop %s 2>/dev/null; docker rm %s 2>/dev/null; true", qName, qName))
		runCmd := buildDockerRunCmd(containerName, targetRecord.Image, project.Deploy)
		out, err := ssh.Run(runCmd)
		if err != nil {
			return fmt.Errorf("rollback docker run: %w\n%s", err, out)
		}
	case "java_jar":
		// JAR: 分步恢复备份并重启（避免一条命令链拼接出错）
		targetDir := project.Deploy.TargetDir
		artifactName := filepath.Base(project.Build.ArtifactFile)
		bakName := fmt.Sprintf("%s.bak", artifactName)
		qTarget := remote.ShellSingleQuote(targetDir)
		qArtifact := remote.ShellSingleQuote(artifactName)
		qBak := remote.ShellSingleQuote(bakName)
		if project.Deploy.StopCmd != "" {
			if _, err := ssh.Run(project.Deploy.StopCmd); err != nil {
				return fmt.Errorf("rollback jar stop: %w", err)
			}
		}
		if out, err := ssh.Run(fmt.Sprintf("test -f %s/%s && mv %s/%s %s/%s || true",
			qTarget, qBak, qTarget, qBak, qTarget, qArtifact)); err != nil {
			return fmt.Errorf("rollback jar restore: %w\n%s", err, out)
		}
		if project.Deploy.StartCmd != "" {
			fullCmd := fmt.Sprintf("cd %s && %s", targetDir, project.Deploy.StartCmd)
			logPath := fmt.Sprintf("%s/deploy-app.log", targetDir)
			if out, err := ssh.RunDetached(fullCmd, logPath); err != nil {
				return fmt.Errorf("rollback jar start: %w\n%s", err, out)
			}
		}
	case "vue_static":
		// 静态: 用部署时生成的 .bak 目录恢复（原子切换的逆操作）
		targetDir := project.Deploy.TargetDir
		bakDir := fmt.Sprintf("%s.bak", targetDir)
		qTarget := remote.ShellSingleQuote(targetDir)
		qBak := remote.ShellSingleQuote(bakDir)
		out, err := ssh.Run(fmt.Sprintf("test -d %s && rm -rf %s && mv %s %s || true",
			qBak, qTarget, qBak, qTarget))
		if err != nil {
			return fmt.Errorf("rollback static: %w\n%s", err, out)
		}
		if project.Deploy.NginxReload {
			reloadCmd := project.Deploy.NginxReloadCmd
			if reloadCmd == "" {
				reloadCmd = "nginx -s reload"
			}
			ssh.Run(reloadCmd)
		}
	default:
		return fmt.Errorf("rollback not implemented for deployer type %s", targetRecord.Deployer)
	}

	return nil
}

// trimHistory 只保留最近 n 条记录
func trimHistory(path string, n int) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := splitLines(string(data))
	if len(lines) <= n {
		return nil
	}
	// 保留最后 n 条
	trimmed := lines[len(lines)-n:]
	content := ""
	for _, line := range trimmed {
		if line != "" {
			content += line + "\n"
		}
	}
	return os.WriteFile(path, []byte(content), 0644)
}

func splitLines(s string) []string {
	var lines []string
	current := ""
	for _, ch := range s {
		if ch == '\n' {
			lines = append(lines, current)
			current = ""
		} else if ch != '\r' {
			current += string(ch)
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}
