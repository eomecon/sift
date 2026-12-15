package rewrite

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, env []string, args ...string) string {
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

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// setupRepo builds the test repository described in the task.
func setupRepo(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	git(t, dir, nil, "init", "-q", "-b", "main", ".")
	git(t, dir, nil, "config", "user.name", "Setup Bot")
	git(t, dir, nil, "config", "user.email", "setup@example.com")
	git(t, dir, nil, "config", "commit.gpgsign", "false")
	git(t, dir, nil, "config", "tag.gpgsign", "false")

	write(t, filepath.Join(dir, "hello.txt"), "one\n")
	git(t, dir, nil, "add", "hello.txt")
	git(t, dir, []string{
		"GIT_AUTHOR_NAME=Old Name",
		"GIT_AUTHOR_EMAIL=old@example.com",
		"GIT_COMMITTER_NAME=Old Name",
		"GIT_COMMITTER_EMAIL=old@example.com",
		"GIT_AUTHOR_DATE=1700000000 +0800",
		"GIT_COMMITTER_DATE=1700000000 +0800",
	}, "commit", "-q", "-m", "first")

	write(t, filepath.Join(dir, "hello.txt"), "two\n")
	git(t, dir, nil, "add", "hello.txt")
	git(t, dir, []string{
		"GIT_AUTHOR_NAME=Other",
		"GIT_AUTHOR_EMAIL=other@example.com",
		"GIT_COMMITTER_NAME=Other",
		"GIT_COMMITTER_EMAIL=other@example.com",
		"GIT_AUTHOR_DATE=1700000100 -0500",
		"GIT_COMMITTER_DATE=1700000100 -0500",
	}, "commit", "-q", "-m", "second")

	git(t, dir, []string{
		"GIT_COMMITTER_NAME=Old Name",
		"GIT_COMMITTER_EMAIL=old@example.com",
		"GIT_COMMITTER_DATE=1700000200 +0800",
	}, "tag", "-a", "v1", "-m", "tag v1")
	return dir
}

func TestRunRewritesIdentities(t *testing.T) {
	dir := setupRepo(t)
	beforeHashes := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(git(t, dir, nil, "log", "--format=%s%x00%H")), "\n") {
		parts := strings.SplitN(line, "\x00", 2)
		beforeHashes[parts[0]] = parts[1]
	}

	mm := filepath.Join(t.TempDir(), "mailmap")
	write(t, mm, "New Name <new@example.com> Old Name <old@example.com>\n")

	var stderr bytes.Buffer
	if err := Run(dir, Options{Mailmaps: []string{mm}, Stderr: &stderr}); err != nil {
		t.Fatalf("Run: %v\n%s", err, stderr.String())
	}
	if !strings.Contains(stderr.String(), "3 个身份") {
		t.Errorf("stderr should report the number of rewritten identities:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "force push") {
		t.Errorf("stderr should mention force push:\n%s", stderr.String())
	}

	// Both commits: author and committer.
	for _, field := range []string{"%an <%ae>", "%cn <%ce>"} {
		log := git(t, dir, nil, "log", "--all", "--format="+field)
		lines := strings.Split(strings.TrimSpace(log), "\n")
		if len(lines) != 2 {
			t.Fatalf("expected 2 commits, got %d", len(lines))
		}
		for _, line := range lines {
			if line != "New Name <new@example.com>" && line != "Other <other@example.com>" {
				t.Errorf("unexpected identity %q", line)
			}
		}
	}

	// The tagger of the annotated tag.
	tagger := strings.TrimSpace(git(t, dir, nil, "for-each-ref", "--format=%(taggername) %(taggeremail)", "refs/tags/v1"))
	if tagger != "New Name <new@example.com>" {
		t.Errorf("tagger = %q, want New Name <new@example.com>", tagger)
	}

	// Other is untouched; the mapped identity is gone.
	logAll := git(t, dir, nil, "log", "--all", "--format=%an <%ae> %cn <%ce>")
	if strings.Contains(logAll, "old@example.com") || strings.Contains(logAll, "Old Name") {
		t.Errorf("mapped identity still present:\n%s", logAll)
	}
	if !strings.Contains(logAll, "Other <other@example.com>") {
		t.Errorf("Other changed unexpectedly:\n%s", logAll)
	}

	// Contents unchanged.
	if got := read(t, filepath.Join(dir, "hello.txt")); got != "two\n" {
		t.Errorf("hello.txt = %q, want %q", got, "two\n")
	}
	diff := git(t, dir, nil, "diff", "--stat", "HEAD")
	if diff != "" {
		t.Errorf("worktree is dirty after rewrite: %s", diff)
	}
	if got := strings.TrimSpace(git(t, dir, nil, "tag", "-l", "v1")); got != "v1" {
		t.Errorf("tag v1 missing")
	}

	// Timestamps and time zones are kept exactly.
	raw := git(t, dir, nil, "log", "--all", "--format=%at %ct")
	for _, want := range []string{"1700000000 1700000000", "1700000100 1700000100"} {
		if !strings.Contains(raw, want) {
			t.Errorf("timestamps %q missing from %q", want, raw)
		}
	}
	ci := git(t, dir, nil, "log", "--all", "--format=%ci")
	if !strings.Contains(ci, "+0800") || !strings.Contains(ci, "-0500") {
		t.Errorf("time zones not preserved: %q", ci)
	}
	tagTime := strings.TrimSpace(git(t, dir, nil, "for-each-ref", "--format=%(taggerdate:raw)", "refs/tags/v1"))
	if !strings.HasPrefix(tagTime, "1700000200 ") || !strings.HasSuffix(tagTime, " +0800") {
		t.Errorf("tag time = %q, want 1700000200 +0800", tagTime)
	}

	// The rewritten commit hash changed, and so did its child (whose parent
	// moved); the untouched author stays Other.
	hashes := func() map[string]string {
		m := make(map[string]string)
		for _, line := range strings.Split(strings.TrimSpace(git(t, dir, nil, "log", "--all", "--format=%s%x00%H")), "\n") {
			parts := strings.SplitN(line, "\x00", 2)
			m[parts[0]] = parts[1]
		}
		return m
	}
	afterHashes := hashes()
	if afterHashes["first"] == "" || afterHashes["second"] == "" {
		t.Fatalf("commits missing after rewrite: %v", afterHashes)
	}
	if afterHashes["first"] == beforeHashes["first"] {
		t.Error("rewritten commit kept its hash")
	}
	if afterHashes["second"] == beforeHashes["second"] {
		t.Error("child commit kept its hash even though its parent changed")
	}
}

func TestRunKeepsMessageAndBlobBytes(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, nil, "init", "-q", "-b", "main", ".")
	git(t, dir, nil, "config", "user.name", "Setup Bot")
	git(t, dir, nil, "config", "user.email", "setup@example.com")
	git(t, dir, nil, "config", "commit.gpgsign", "false")
	git(t, dir, nil, "config", "tag.gpgsign", "false")

	// A blob that contains an identity line and a NUL byte.
	blob := "blob\n\x00author Old Name <old@example.com> 1 +0000\n"
	write(t, filepath.Join(dir, "data.bin"), blob)
	git(t, dir, nil, "add", "data.bin")
	msg := "subject with old@example.com inside\n\nauthor Old Name <old@example.com> 1 +0000\n"
	msgFile := filepath.Join(t.TempDir(), "msg.txt")
	write(t, msgFile, msg)
	git(t, dir, []string{
		"GIT_AUTHOR_NAME=Old Name",
		"GIT_AUTHOR_EMAIL=old@example.com",
		"GIT_COMMITTER_NAME=Old Name",
		"GIT_COMMITTER_EMAIL=old@example.com",
	}, "commit", "-q", "-F", msgFile)

	mm := filepath.Join(t.TempDir(), "mailmap")
	write(t, mm, "New Name <new@example.com> Old Name <old@example.com>\n")
	if err := Run(dir, Options{Mailmaps: []string{mm}, Stderr: &bytes.Buffer{}}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := read(t, filepath.Join(dir, "data.bin")); got != blob {
		t.Errorf("blob changed:\n got %q\nwant %q", got, blob)
	}
}

func TestRunRefusesDirtyWorktree(t *testing.T) {
	for _, force := range []bool{false, true} {
		dir := setupRepo(t)
		before := git(t, dir, nil, "log", "--all", "--format=%H %an <%ae>")

		write(t, filepath.Join(dir, "hello.txt"), "dirty\n")
		mm := filepath.Join(t.TempDir(), "mailmap")
		write(t, mm, "New Name <new@example.com> Old Name <old@example.com>\n")

		err := Run(dir, Options{Mailmaps: []string{mm}, Force: force, Stderr: &bytes.Buffer{}})
		if err == nil {
			t.Fatalf("force=%v: Run should fail on a dirty worktree", force)
		}
		if got := read(t, filepath.Join(dir, "hello.txt")); got != "dirty\n" {
			t.Errorf("force=%v: local change was lost: %q", force, got)
		}
		if after := git(t, dir, nil, "log", "--all", "--format=%H %an <%ae>"); after != before {
			t.Errorf("force=%v: history changed despite refusal", force)
		}
	}
}

func TestRunRefusesStagedChange(t *testing.T) {
	dir := setupRepo(t)
	before := git(t, dir, nil, "log", "--all", "--format=%H")
	write(t, filepath.Join(dir, "hello.txt"), "staged\n")
	git(t, dir, nil, "add", "hello.txt")

	mm := filepath.Join(t.TempDir(), "mailmap")
	write(t, mm, "New Name <new@example.com> Old Name <old@example.com>\n")
	if err := Run(dir, Options{Mailmaps: []string{mm}, Force: true, Stderr: &bytes.Buffer{}}); err == nil {
		t.Fatal("Run should fail with staged changes")
	}
	if after := git(t, dir, nil, "log", "--all", "--format=%H"); after != before {
		t.Error("history changed despite refusal")
	}
}

func TestRunRefusesExistingRemoteLayout(t *testing.T) {
	dir := setupRepo(t)
	// A repository with a remote other than origin is not a fresh clone.
	git(t, dir, nil, "remote", "add", "upstream", dir)
	mm := filepath.Join(t.TempDir(), "mailmap")
	write(t, mm, "New Name <new@example.com> Old Name <old@example.com>\n")

	before := git(t, dir, nil, "log", "--all", "--format=%H")
	err := Run(dir, Options{Mailmaps: []string{mm}, Stderr: &bytes.Buffer{}})
	if err == nil {
		t.Fatal("Run should refuse a repo that does not look like a fresh clone")
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Errorf("error should suggest --force: %v", err)
	}
	if after := git(t, dir, nil, "log", "--all", "--format=%H"); after != before {
		t.Error("history changed despite refusal")
	}
}

func TestRunRefusesBranchAheadOfUpstream(t *testing.T) {
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	git(t, base, nil, "init", "-q", "--bare", "-b", "main", origin)

	seed := setupRepo(t)
	git(t, seed, nil, "remote", "add", "origin", origin)
	git(t, seed, nil, "push", "-q", "origin", "main")

	clone := filepath.Join(base, "clone")
	git(t, base, nil, "clone", "-q", origin, clone)
	git(t, clone, nil, "config", "user.name", "Clone Bot")
	git(t, clone, nil, "config", "user.email", "clone@example.com")
	git(t, clone, nil, "config", "commit.gpgsign", "false")
	write(t, filepath.Join(clone, "local.txt"), "local\n")
	git(t, clone, nil, "add", "local.txt")
	git(t, clone, nil, "commit", "-q", "-m", "local only")

	mm := filepath.Join(t.TempDir(), "mailmap")
	write(t, mm, "New Name <new@example.com> Old Name <old@example.com>\n")
	err := Run(clone, Options{Mailmaps: []string{mm}, Stderr: &bytes.Buffer{}})
	if err == nil {
		t.Fatal("Run should refuse when a local branch is ahead of its upstream")
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Errorf("error should mention --force: %v", err)
	}
}

func TestRunRefusesStash(t *testing.T) {
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	git(t, base, nil, "init", "-q", "--bare", "-b", "main", origin)

	seed := setupRepo(t)
	git(t, seed, nil, "remote", "add", "origin", origin)
	git(t, seed, nil, "push", "-q", "origin", "main", "refs/tags/v1")

	clone := filepath.Join(base, "clone")
	git(t, base, nil, "clone", "-q", origin, clone)
	git(t, clone, nil, "config", "user.name", "Clone Bot")
	git(t, clone, nil, "config", "user.email", "clone@example.com")

	write(t, filepath.Join(clone, "hello.txt"), "stashed\n")
	git(t, clone, nil, "stash", "push", "-q", "-m", "stash")
	if strings.TrimSpace(git(t, clone, nil, "status", "--porcelain", "--untracked-files=no")) != "" {
		t.Fatal("worktree should be clean after stashing")
	}

	before := git(t, clone, nil, "log", "--all", "--format=%H")
	mm := filepath.Join(t.TempDir(), "mailmap")
	write(t, mm, "New Name <new@example.com> Old Name <old@example.com>\n")
	if err := Run(clone, Options{Mailmaps: []string{mm}, Stderr: &bytes.Buffer{}}); err == nil {
		t.Fatal("Run should refuse when a stash exists")
	}
	if after := git(t, clone, nil, "log", "--all", "--format=%H"); after != before {
		t.Error("history changed despite refusal")
	}
}

func TestRunAllowedWithOriginOnly(t *testing.T) {
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	git(t, base, nil, "init", "-q", "--bare", "-b", "main", origin)

	seed := setupRepo(t)
	git(t, seed, nil, "remote", "add", "origin", origin)
	git(t, seed, nil, "push", "-q", "origin", "main", "refs/tags/v1")

	clone := filepath.Join(base, "clone")
	git(t, base, nil, "clone", "-q", origin, clone)

	mm := filepath.Join(t.TempDir(), "mailmap")
	write(t, mm, "New Name <new@example.com> Old Name <old@example.com>\n")
	if err := Run(clone, Options{Mailmaps: []string{mm}, Stderr: &bytes.Buffer{}}); err != nil {
		t.Fatalf("Run on a fresh clone: %v", err)
	}
	if got := read(t, filepath.Join(clone, "hello.txt")); got != "two\n" {
		t.Errorf("hello.txt = %q", got)
	}
	if remotes := git(t, clone, nil, "remote"); strings.TrimSpace(remotes) != "origin" {
		t.Errorf("remote should be kept: %q", remotes)
	}
}
