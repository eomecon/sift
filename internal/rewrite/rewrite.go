// Package rewrite applies a mailmap to a repository's history.
package rewrite

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/eomecon/sift/internal/mailmap"
	"github.com/eomecon/sift/internal/stream"
)

// Options configures a rewrite.
type Options struct {
	Mailmaps []string
	Force    bool
	Stderr   io.Writer
}

// Run rewrites the history of the repository at dir.
func Run(dir string, opts Options) error {
	mm, err := mailmap.Load(opts.Mailmaps)
	if err != nil {
		return err
	}
	git := func(args ...string) *exec.Cmd {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		return cmd
	}
	output := func(args ...string) (string, error) {
		var stderr bytes.Buffer
		cmd := git(args...)
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
		}
		return string(out), nil
	}

	if out, err := output("rev-parse", "--is-inside-work-tree"); err != nil {
		return fmt.Errorf("当前目录不是 Git 仓库: %w", err)
	} else if strings.TrimSpace(out) != "true" {
		return fmt.Errorf("当前目录不是 Git 工作区")
	}

	// fast-export, fast-import and reset all work on the repository as a
	// whole, so run them from its top level.
	top, err := output("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	dir = strings.TrimSpace(top)
	git = func(args ...string) *exec.Cmd {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		return cmd
	}

	if err := checkClean(dir); err != nil {
		return err
	}
	if _, err := output("symbolic-ref", "-q", "HEAD"); err != nil {
		return fmt.Errorf("当前处于 detached HEAD，请先切到分支再运行")
	}
	if !opts.Force {
		if err := checkFreshClone(dir); err != nil {
			return err
		}
	}

	exportFile, err := os.CreateTemp("", "sift-export-*.fast")
	if err != nil {
		return err
	}
	defer os.Remove(exportFile.Name())
	defer exportFile.Close()

	export := git("fast-export", "--all", "--reencode=yes", "--signed-tags=strip")
	export.Stderr = opts.Stderr
	export.Stdout = exportFile
	if err := export.Run(); err != nil {
		return fmt.Errorf("git fast-export 失败: %w", err)
	}
	if _, err := exportFile.Seek(0, io.SeekStart); err != nil {
		return err
	}

	importFile, err := os.CreateTemp("", "sift-import-*.fast")
	if err != nil {
		return err
	}
	defer os.Remove(importFile.Name())
	defer importFile.Close()

	rewritten, err := stream.Rewrite(bufio.NewReader(exportFile), importFile, mm)
	if err != nil {
		return err
	}
	if err := importFile.Sync(); err != nil {
		return err
	}
	if _, err := importFile.Seek(0, io.SeekStart); err != nil {
		return err
	}

	// --force lets fast-import move the checked-out branch; the worktree was
	// already checked to be clean, so the following reset --hard is safe.
	importCmd := git("fast-import", "--quiet", "--force")
	importCmd.Stdin = importFile
	importCmd.Stderr = opts.Stderr
	if err := importCmd.Run(); err != nil {
		return fmt.Errorf(`git fast-import 失败: %v

仓库现在可能是不完整的。请删掉这份克隆重新来一次，不要在这个目录继续操作。`, err)
	}

	for _, args := range [][]string{
		{"reset", "--hard"},
		{"reflog", "expire", "--expire=now", "--all"},
		{"gc", "--prune=now"},
	} {
		cmd := git(args...)
		cmd.Stdout = io.Discard
		cmd.Stderr = opts.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("git %s 失败: %w", strings.Join(args, " "), err)
		}
	}

	fmt.Fprintf(opts.Stderr, "改写了 %d 个身份。\n", rewritten)
	fmt.Fprintln(opts.Stderr, "历史只在本地改写，旧提交哈希已失效；推送到远端需要你自己 force push。")
	return nil
}

// checkClean refuses to run when tracked files have staged or unstaged
// changes, because reset --hard would throw them away.
func checkClean(dir string) error {
	cmd := exec.Command("git", "status", "--porcelain", "--untracked-files=no")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("git status 失败: %v\n%s", err, stderr.String())
	}
	if len(bytes.TrimSpace(out)) > 0 {
		return fmt.Errorf("工作区不干净（有未提交或已暂存的修改），先提交或 stash 再运行；--force 也不会跳过这条检查")
	}
	return nil
}

// checkFreshClone accepts a repository with no remote (a local test repo) or
// one that looks like a fresh clone of origin.
func checkFreshClone(dir string) error {
	remotes, err := gitLines(dir, "remote")
	if err != nil {
		return err
	}
	switch {
	case len(remotes) == 0:
		return nil
	case len(remotes) == 1 && remotes[0] == "origin":
	default:
		return refuseToRun(fmt.Sprintf("仓库有 %d 个 remote：%s", len(remotes), strings.Join(remotes, ", ")))
	}

	if _, err := gitLines(dir, "rev-parse", "-q", "--verify", "refs/stash"); err == nil {
		return refuseToRun("仓库里有 stash")
	}

	ahead, err := branchesAhead(dir)
	if err != nil {
		return err
	}
	if len(ahead) > 0 {
		return refuseToRun("这些本地分支超前于上游：" + strings.Join(ahead, ", "))
	}
	return nil
}

func refuseToRun(why string) error {
	return fmt.Errorf(`%s，看起来不是一份新克隆，拒绝改写历史。

请先单独克隆一份再运行:
    git clone <url> <dir>
    cd <dir>
    sift rewrite --mailmap <file>

确认要在当前仓库上操作，请明确加上 --force（工作区仍然必须干净）。`, why)
}

// branchesAhead lists local branches with commits their upstream does not
// have. A branch without an upstream falls back to origin/<name>; when neither
// exists the branch counts as ahead.
func branchesAhead(dir string) ([]string, error) {
	lines, err := gitLines(dir, "for-each-ref", "--format=%(refname)%00%(upstream)", "refs/heads")
	if err != nil {
		return nil, err
	}
	var ahead []string
	for _, line := range lines {
		fields := strings.SplitN(line, "\x00", 2)
		ref := fields[0]
		upstream := ""
		if len(fields) == 2 {
			upstream = fields[1]
		}
		name := strings.TrimPrefix(ref, "refs/heads/")
		if upstream == "" {
			upstream = "refs/remotes/origin/" + name
			if _, err := gitLines(dir, "rev-parse", "-q", "--verify", upstream); err != nil {
				ahead = append(ahead, name)
				continue
			}
		}
		count, err := gitLines(dir, "rev-list", "--count", upstream+".."+ref)
		if err != nil {
			return nil, err
		}
		if n, err := strconv.Atoi(count[0]); err != nil || n > 0 {
			ahead = append(ahead, name)
		}
	}
	return ahead, nil
}

func gitLines(dir string, args ...string) ([]string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	text := strings.TrimSuffix(string(out), "\n")
	if text == "" {
		return nil, nil
	}
	return strings.Split(text, "\n"), nil
}
