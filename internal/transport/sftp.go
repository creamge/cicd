package transport

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"cicd/internal/remote"

	"github.com/pkg/sftp"
)

// UploadFile 通过 SFTP 上传单个文件。
// sshClient 只需提供底层 ssh.Client（SSHConnProvider），不依赖具体 *SSHClient。
func UploadFile(sshClient remote.SSHConnProvider, localPath, remotePath string) error {
	sftpClient, err := sftp.NewClient(sshClient.GetClient())
	if err != nil {
		return fmt.Errorf("create sftp client: %w", err)
	}
	defer sftpClient.Close()

	// 确保远端目录存在（remoteDir 是远端 Linux 路径，必须用正斜杠）
	remoteDir := filepath.ToSlash(filepath.Dir(remotePath))
	if err := sftpClient.MkdirAll(remoteDir); err != nil {
		return fmt.Errorf("mkdir remote %s: %w", remoteDir, err)
	}

	localFile, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open local file %s: %w", localPath, err)
	}
	defer localFile.Close()

	remoteFile, err := sftpClient.Create(remotePath)
	if err != nil {
		return fmt.Errorf("create remote file %s: %w", remotePath, err)
	}
	defer remoteFile.Close()

	if _, err := io.Copy(remoteFile, localFile); err != nil {
		return fmt.Errorf("copy file content: %w", err)
	}

	return nil
}

// UploadDir 通过 SFTP 递归上传目录。
// sshClient 只需提供底层 ssh.Client（SSHConnProvider），不依赖具体 *SSHClient。
func UploadDir(sshClient remote.SSHConnProvider, localDir, remoteDir string) error {
	sftpClient, err := sftp.NewClient(sshClient.GetClient())
	if err != nil {
		return fmt.Errorf("create sftp client: %w", err)
	}
	defer sftpClient.Close()

	// 确保远端根目录存在
	if err := sftpClient.MkdirAll(remoteDir); err != nil {
		return fmt.Errorf("mkdir remote %s: %w", remoteDir, err)
	}

	return uploadDirRecursive(sftpClient, localDir, remoteDir)
}

// remoteJoin 拼接远端路径（强制正斜杠，远端为 Linux）
func remoteJoin(parts ...string) string {
	return filepath.ToSlash(filepath.Join(parts...))
}

func uploadDirRecursive(sftpClient *sftp.Client, localDir, remoteDir string) error {
	entries, err := os.ReadDir(localDir)
	if err != nil {
		return fmt.Errorf("read local dir %s: %w", localDir, err)
	}

	for _, entry := range entries {
		localPath := filepath.Join(localDir, entry.Name())
		remotePath := remoteJoin(remoteDir, entry.Name())

		if entry.IsDir() {
			if err := sftpClient.MkdirAll(remotePath); err != nil {
				return fmt.Errorf("mkdir remote %s: %w", remotePath, err)
			}
			if err := uploadDirRecursive(sftpClient, localPath, remotePath); err != nil {
				return err
			}
		} else {
			if err := uploadSingleFile(sftpClient, localPath, remotePath); err != nil {
				return err
			}
		}
	}
	return nil
}

func uploadSingleFile(sftpClient *sftp.Client, localPath, remotePath string) error {
	localFile, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", localPath, err)
	}
	defer localFile.Close()

	remoteFile, err := sftpClient.Create(remotePath)
	if err != nil {
		return fmt.Errorf("create remote %s: %w", remotePath, err)
	}
	defer remoteFile.Close()

	_, err = io.Copy(remoteFile, localFile)
	return err
}
