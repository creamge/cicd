package source

import (
	"fmt"
	"os"
	"path/filepath"
)

// LocalWorkDir 校验本地项目路径存在并返回绝对路径。
// 当 project 配置了 local_path 时由 pipeline 调用，替代 git Pull。
func LocalWorkDir(localPath string) (string, error) {
	if localPath == "" {
		return "", fmt.Errorf("local_path is empty")
	}

	absPath, err := filepath.Abs(localPath)
	if err != nil {
		return "", fmt.Errorf("resolve local_path %q: %w", localPath, err)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("local_path %q does not exist", absPath)
		}
		return "", fmt.Errorf("stat local_path %q: %w", absPath, err)
	}

	if !info.IsDir() {
		return "", fmt.Errorf("local_path %q is not a directory", absPath)
	}

	return absPath, nil
}
