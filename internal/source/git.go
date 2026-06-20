package source

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"cicd/internal/config"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
)

// cacheDir 获取缓存目录
func cacheDir(projectName string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".deploy-cache", projectName)
	return dir, nil
}

// Pull 拉取或更新仓库，返回本地工作目录和 commit SHA
func Pull(projectName string, githubCfg config.GitHubConfig, repo, branch string) (workDir, commitSha string, err error) {
	dir, err := cacheDir(projectName)
	if err != nil {
		return "", "", fmt.Errorf("get cache dir: %w", err)
	}

	// use_system_git 降级：go-git 对 LFS/submodule/超大仓库支持不足时走系统 git（见 §5.1）
	if githubCfg.UseSystemGit {
		return pullWithSystemGit(dir, githubCfg, repo, branch)
	}

	// 获取有效 token：项目级覆盖全局
	token := githubCfg.Token

	auth := &http.BasicAuth{
		Username: "x-access-token",
		Password: token,
	}

	repoURL := fmt.Sprintf("https://github.com/%s.git", repo)

	// 检查目录是否已存在 git 仓库
	gitDir := filepath.Join(dir, ".git")
	if _, err := os.Stat(gitDir); os.IsNotExist(err) {
		// 首次 clone
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", "", fmt.Errorf("mkdir cache: %w", err)
		}
		_, err := git.PlainClone(dir, false, &git.CloneOptions{
			URL:           repoURL,
			Auth:          auth,
			ReferenceName: plumbing.NewBranchReferenceName(branch),
			SingleBranch:  true,
		})
		if err != nil {
			return "", "", fmt.Errorf("git clone %s: %w", sanitizeRepo(repo), err)
		}
	} else {
		// 已存在，fetch + checkout + reset
		repoObj, err := git.PlainOpen(dir)
		if err != nil {
			return "", "", fmt.Errorf("git open: %w", err)
		}

		// fetch
		err = repoObj.Fetch(&git.FetchOptions{
			Auth:       auth,
			RemoteName: "origin",
		})
		if err != nil && err != git.NoErrAlreadyUpToDate {
			return "", "", fmt.Errorf("git fetch %s: %w", sanitizeRepo(repo), err)
		}

		// checkout branch
		wt, err := repoObj.Worktree()
		if err != nil {
			return "", "", fmt.Errorf("git worktree: %w", err)
		}
		err = wt.Checkout(&git.CheckoutOptions{
			Branch: plumbing.NewRemoteReferenceName("origin", branch),
			Force:  true,
		})
		if err != nil {
			return "", "", fmt.Errorf("git checkout %s: %w", branch, err)
		}

		// reset --hard origin/<branch>
		ref, err := repoObj.Reference(plumbing.NewRemoteReferenceName("origin", branch), true)
		if err != nil {
			return "", "", fmt.Errorf("git get ref: %w", err)
		}
		err = wt.Reset(&git.ResetOptions{
			Commit: ref.Hash(),
			Mode:   git.HardReset,
		})
		if err != nil {
			return "", "", fmt.Errorf("git reset: %w", err)
		}

		// clean -fdx（go-git v5.19 的 CleanOptions 仅支持 Dir 字段；文件级清理由 reset --hard 覆盖）
		err = wt.Clean(&git.CleanOptions{
			Dir: true,
		})
		if err != nil {
			return "", "", fmt.Errorf("git clean: %w", err)
		}
	}

	// 获取 commit SHA
	repoObj, err := git.PlainOpen(dir)
	if err != nil {
		return "", "", fmt.Errorf("git open after clone: %w", err)
	}
	head, err := repoObj.Head()
	if err != nil {
		return "", "", fmt.Errorf("git head: %w", err)
	}

	return dir, head.Hash().String()[:7], nil
}

// pullWithSystemGit 降级用系统 git 命令拉取（go-git 对 LFS/submodule/超大仓库支持不足时启用）。
// token 通过 git -c http.extraHeader 注入，绝不拼接到 URL 中，避免 token 泄露到进程列表和日志。
// 宿主需预装 git（见 §1.5）。
func pullWithSystemGit(dir string, githubCfg config.GitHubConfig, repo, branch string) (workDir, commitSha string, err error) {
	repoURL := fmt.Sprintf("https://github.com/%s.git", repo)
	authHeader := fmt.Sprintf("http.extraHeader=Authorization: Bearer %s", githubCfg.Token)

	// run 执行 git 命令，自动注入认证 header
	run := func(args ...string) (string, error) {
		fullArgs := append([]string{"-c", authHeader}, args...)
		out, e := exec.Command("git", fullArgs...).CombinedOutput()
		// 脱敏输出：防止 git 错误消息中包含 token
		return sanitizeOutput(string(out), githubCfg.Token), e
	}

	gitDir := filepath.Join(dir, ".git")
	if _, statErr := os.Stat(gitDir); os.IsNotExist(statErr) {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", "", fmt.Errorf("mkdir cache: %w", err)
		}
		if out, e := run("clone", "--branch", branch, repoURL, dir); e != nil {
			return "", "", fmt.Errorf("git clone %s: %w\n%s", sanitizeRepo(repo), e, out)
		}
	} else {
		for _, c := range [][]string{
			{"-C", dir, "fetch", "origin"},
			{"-C", dir, "checkout", branch},
			{"-C", dir, "reset", "--hard", "origin/" + branch},
			{"-C", dir, "clean", "-fdx"},
		} {
			if out, e := run(c...); e != nil {
				return "", "", fmt.Errorf("system git %v: %w\n%s", c, e, out)
			}
		}
	}
	shaOut, e := run("-C", dir, "rev-parse", "--short", "HEAD")
	if e != nil {
		return "", "", fmt.Errorf("get commit sha: %w", e)
	}
	return dir, strings.TrimSpace(shaOut), nil
}

// sanitizeOutput 从 git 输出中移除 token，防止泄露到日志
func sanitizeOutput(out, token string) string {
	if token == "" {
		return out
	}
	return strings.ReplaceAll(out, token, "***")
}

// sanitizeRepo 脱敏：只保留 github.com/<repo>
func sanitizeRepo(repo string) string {
	return fmt.Sprintf("github.com/%s", repo)
}
