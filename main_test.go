package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	buildErr  error
	binPath   string
)

// buildSift builds the command once for the integration tests.
func buildSift(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "sift-bin-*")
		if err != nil {
			buildErr = err
			return
		}
		binPath = filepath.Join(dir, "sift")
		cmd := exec.Command("go", "build", "-o", binPath, ".")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			buildErr = err
			t.Logf("go build: %v\n%s", err, stderr.String())
		}
	})
	if buildErr != nil {
		t.Fatalf("build sift: %v", buildErr)
	}
	return binPath
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return string(out)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func sift(t *testing.T, dir string, args ...string) (string, string, error) {
	t.Helper()
	cmd := exec.Command(buildSift(t), args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// fixture is the repository described in the task.
func fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, nil, "init", "-q", "-b", "main", ".")
	runGit(t, dir, nil, "config", "user.name", "Setup Bot")
	runGit(t, dir, nil, "config", "user.email", "setup@example.com")
	runGit(t, dir, nil, "config", "commit.gpgsign", "false")
	runGit(t, dir, nil, "config", "tag.gpgsign", "false")

	writeFile(t, filepath.Join(dir, "hello.txt"), "one\n")
	runGit(t, dir, nil, "add", "hello.txt")
	runGit(t, dir, []string{
		"GIT_AUTHOR_NAME=Old Name",
		"GIT_AUTHOR_EMAIL=old@example.com",
		"GIT_COMMITTER_NAME=Old Name",
		"GIT_COMMITTER_EMAIL=old@example.com",
		"GIT_AUTHOR_DATE=1700000000 +0800",
		"GIT_COMMITTER_DATE=1700000000 +0800",
	}, "commit", "-q", "-m", "first")

	writeFile(t, filepath.Join(dir, "hello.txt"), "two\n")
	runGit(t, dir, nil, "add", "hello.txt")
	runGit(t, dir, []string{
		"GIT_AUTHOR_NAME=Other",
		"GIT_AUTHOR_EMAIL=other@example.com",
		"GIT_COMMITTER_NAME=Other",
		"GIT_COMMITTER_EMAIL=other@example.com",
		"GIT_AUTHOR_DATE=1700000100 +0800",
		"GIT_COMMITTER_DATE=1700000100 +0800",
	}, "commit", "-q", "-m", "second")

	runGit(t, dir, []string{
		"GIT_COMMITTER_NAME=Old Name",
		"GIT_COMMITTER_EMAIL=old@example.com",
		"GIT_COMMITTER_DATE=1700000200 +0800",
	}, "tag", "-a", "v1", "-m", "tag v1")
	return dir
}

func TestRewriteCommand(t *testing.T) {
	dir := fixture(t)
	first := strings.Fields(runGit(t, dir, nil, "rev-list", "--max-parents=0", "HEAD"))[0]

	mailmap := filepath.Join(t.TempDir(), "mailmap")
	writeFile(t, mailmap, "New Name <new@example.com> Old Name <old@example.com>\n")

	_, stderr, err := sift(t, dir, "rewrite", "--mailmap", mailmap)
	if err != nil {
		t.Fatalf("sift rewrite failed: %v\n%s", err, stderr)
	}
	if !strings.Contains(stderr, "3") {
		t.Errorf("stderr should report how many identities were rewritten:\n%s", stderr)
	}
	if !strings.Contains(stderr, "force push") {
		t.Errorf("stderr should say a force push is needed:\n%s", stderr)
	}

	// First commit: author and committer both rewritten.
	firstHash := strings.Fields(runGit(t, dir, nil, "log", "--all", "--format=%H", "--grep=^first$"))[0]
	ident := strings.TrimSpace(runGit(t, dir, nil, "log", "-1", "--format=%an <%ae>|%cn <%ce>", firstHash))
	if ident != "New Name <new@example.com>|New Name <new@example.com>" {
		t.Errorf("first commit identity = %q", ident)
	}
	// Second commit: author unchanged.
	second := strings.TrimSpace(runGit(t, dir, nil, "log", "-1", "--format=%an <%ae>", "HEAD"))
	if second != "Other <other@example.com>" {
		t.Errorf("second commit author = %q, want Other <other@example.com>", second)
	}
	// Annotated tag: tagger rewritten.
	tagger := strings.TrimSpace(runGit(t, dir, nil, "for-each-ref", "--format=%(taggername) %(taggeremail)", "refs/tags/v1"))
	if tagger != "New Name <new@example.com>" {
		t.Errorf("tagger = %q, want New Name <new@example.com>", tagger)
	}
	if typ := strings.TrimSpace(runGit(t, dir, nil, "cat-file", "-t", "v1")); typ != "tag" {
		t.Errorf("v1 should stay an annotated tag, got %q", typ)
	}
	// No trace of the old identity in any commit's author/committer.
	logAll := runGit(t, dir, nil, "log", "--all", "--format=%an <%ae> %cn <%ce>")
	if strings.Contains(logAll, "old@example.com") || strings.Contains(logAll, "Old Name") {
		t.Errorf("old identity still present:\n%s", logAll)
	}
	// Contents untouched.
	if got := readFile(t, filepath.Join(dir, "hello.txt")); got != "two\n" {
		t.Errorf("hello.txt = %q, want %q", got, "two\n")
	}
	if status := strings.TrimSpace(runGit(t, dir, nil, "status", "--porcelain", "--untracked-files=no")); status != "" {
		t.Errorf("worktree dirty after rewrite: %q", status)
	}
	// The rewritten commit's hash changed.
	if now := strings.TrimSpace(runGit(t, dir, nil, "rev-list", "--max-parents=0", "HEAD")); now == first {
		t.Error("rewritten commit kept its hash")
	} else if now == "" {
		t.Error("root commit missing after rewrite")
	}
}

func TestRewriteCommandRefusesDirtyWorktree(t *testing.T) {
	dir := fixture(t)
	mailmap := filepath.Join(t.TempDir(), "mailmap")
	writeFile(t, mailmap, "New Name <new@example.com> Old Name <old@example.com>\n")

	before := runGit(t, dir, nil, "log", "--all", "--format=%H %an <%ae>")
	writeFile(t, filepath.Join(dir, "hello.txt"), "dirty\n")

	for _, args := range [][]string{
		{"rewrite", "--mailmap", mailmap},
		{"rewrite", "--mailmap", mailmap, "--force"},
	} {
		_, stderr, err := sift(t, dir, args...)
		if err == nil {
			t.Fatalf("%v: command should exit non-zero on a dirty worktree", args)
		}
		if !strings.Contains(stderr, "工作区不干净") {
			t.Errorf("%v: stderr should explain the dirty worktree:\n%s", args, stderr)
		}
		if got := readFile(t, filepath.Join(dir, "hello.txt")); got != "dirty\n" {
			t.Errorf("%v: local change was lost: %q", args, got)
		}
		if after := runGit(t, dir, nil, "log", "--all", "--format=%H %an <%ae>"); after != before {
			t.Errorf("%v: history changed despite refusal", args)
		}
	}
}

func TestRewriteCommandRefusesNonFreshClone(t *testing.T) {
	dir := fixture(t)
	runGit(t, dir, nil, "remote", "add", "upstream", dir)
	mailmap := filepath.Join(t.TempDir(), "mailmap")
	writeFile(t, mailmap, "New Name <new@example.com> Old Name <old@example.com>\n")

	before := runGit(t, dir, nil, "log", "--all", "--format=%H")
	_, stderr, err := sift(t, dir, "rewrite", "--mailmap", mailmap)
	if err == nil {
		t.Fatalf("command should refuse a repo that does not look like a fresh clone\n%s", stderr)
	}
	if !strings.Contains(stderr, "--force") || !strings.Contains(stderr, "clone") {
		t.Errorf("stderr should point at cloning or --force:\n%s", stderr)
	}
	if after := runGit(t, dir, nil, "log", "--all", "--format=%H"); after != before {
		t.Error("history changed despite refusal")
	}
}

func TestRewriteCommandRequiresMailmap(t *testing.T) {
	dir := fixture(t)
	_, stderr, err := sift(t, dir, "rewrite")
	if err == nil {
		t.Fatalf("command should fail without --mailmap")
	}
	if !strings.Contains(stderr, "--mailmap") {
		t.Errorf("stderr should mention --mailmap:\n%s", stderr)
	}
}

func TestRewriteCommandRejectsEmptyMapping(t *testing.T) {
	dir := fixture(t)
	mailmap := filepath.Join(t.TempDir(), "mailmap")
	writeFile(t, mailmap, "Name <> <old@example.com>\n")

	before := runGit(t, dir, nil, "log", "--all", "--format=%H")
	if _, stderr, err := sift(t, dir, "rewrite", "--mailmap", mailmap); err == nil {
		t.Fatalf("command should fail when a mapping empties the email\n%s", stderr)
	}
	if after := runGit(t, dir, nil, "log", "--all", "--format=%H"); after != before {
		t.Error("history changed despite an invalid mailmap")
	}
}

// A signed commit loses its signature: the rewrite cannot keep it valid.
func TestRewriteCommandDropsSignatures(t *testing.T) {
	dir := fixture(t)
	tree := strings.TrimSpace(runGit(t, dir, nil, "rev-parse", "HEAD^{tree}"))
	parent := strings.TrimSpace(runGit(t, dir, nil, "rev-parse", "HEAD"))
	body := "tree " + tree + "\n" +
		"parent " + parent + "\n" +
		"author Old Name <old@example.com> 1700000300 +0800\n" +
		"committer Old Name <old@example.com> 1700000300 +0800\n" +
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n iQEzBAABCAAdFiEE\n -----END PGP SIGNATURE-----\n" +
		"\nsigned commit\n"
	objDir := t.TempDir()
	objFile := filepath.Join(objDir, "commit")
	writeFile(t, objFile, body)
	signed := strings.TrimSpace(runGit(t, dir, nil, "hash-object", "-t", "commit", "-w", "--literally", objFile))
	runGit(t, dir, nil, "update-ref", "refs/heads/main", signed)
	if !strings.Contains(runGit(t, dir, nil, "cat-file", "commit", "HEAD"), "gpgsig") {
		t.Fatal("fixture commit should carry a signature")
	}

	mailmap := filepath.Join(t.TempDir(), "mailmap")
	writeFile(t, mailmap, "New Name <new@example.com> Old Name <old@example.com>\n")
	if _, stderr, err := sift(t, dir, "rewrite", "--mailmap", mailmap); err != nil {
		t.Fatalf("sift rewrite: %v\n%s", err, stderr)
	}

	obj := runGit(t, dir, nil, "cat-file", "commit", "HEAD")
	if strings.Contains(obj, "gpgsig") {
		t.Errorf("signature should be dropped:\n%s", obj)
	}
	if !strings.Contains(obj, "author New Name <new@example.com>") {
		t.Errorf("author not rewritten:\n%s", obj)
	}
	if !strings.Contains(obj, "\nsigned commit\n") {
		t.Errorf("message changed:\n%s", obj)
	}
}

func TestVersionCommand(t *testing.T) {
	stdout, stderr, err := sift(t, t.TempDir(), "version")
	if err != nil {
		t.Fatalf("sift version: %v\n%s", err, stderr)
	}
	if !strings.HasPrefix(stdout, "sift ") {
		t.Errorf("version output = %q, want a \"sift <version>\" line", stdout)
	}
	if strings.TrimSpace(strings.TrimPrefix(stdout, "sift ")) == "" {
		t.Errorf("version output carries no version: %q", stdout)
	}
}
