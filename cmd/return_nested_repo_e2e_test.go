package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initNestedGitRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "init", "-b", "main")
	gitCmd(t, dir, "config", "user.email", "test@example.com")
	gitCmd(t, dir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "work.txt"), []byte("nested work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", "work.txt")
	gitCmd(t, dir, "commit", "-m", "nested commit")
}

func TestReturnForceRemovesUntrackedNestedRepoAndRestoresReuse(t *testing.T) {
	repoDir, homeDir := setupTestRepo(t)

	lease := acquireLeaseJSON(t, repoDir, homeDir, "nested-force")
	nestedDir := filepath.Join(lease.Path, "nested-repo")
	initNestedGitRepo(t, nestedDir)

	_, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "return", "--force", lease.Path)
	if code != 0 {
		t.Fatalf("return --force failed (code %d): %s", code, stderr)
	}

	if _, err := os.Stat(nestedDir); !os.IsNotExist(err) {
		t.Fatalf("expected return --force to remove untracked nested repo %s, stat err=%v", nestedDir, err)
	}

	entries := statusEntries(t, repoDir, homeDir)
	if len(entries) != 1 || entries[0].Status != "available" {
		t.Fatalf("expected slot to be available after return --force, got %+v", entries)
	}

	reused := acquireLeaseJSON(t, repoDir, homeDir, "reused-after-force")
	if reused.Path != lease.Path {
		t.Fatalf("expected get to reuse slot %s after return --force, got %s", lease.Path, reused.Path)
	}
}

func TestReturnForceRemovesUntrackedNestedWorktree(t *testing.T) {
	repoDir, homeDir := setupTestRepo(t)

	lease := acquireLeaseJSON(t, repoDir, homeDir, "nested-wt-force")

	externalRepo := filepath.Join(t.TempDir(), "external")
	initNestedGitRepo(t, externalRepo)
	nestedWT := filepath.Join(lease.Path, "nested-wt")
	gitCmd(t, externalRepo, "worktree", "add", "--detach", nestedWT, "HEAD")

	_, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "return", "--force", lease.Path)
	if code != 0 {
		t.Fatalf("return --force failed (code %d): %s", code, stderr)
	}

	if _, err := os.Stat(nestedWT); !os.IsNotExist(err) {
		t.Fatalf("expected return --force to remove untracked nested worktree %s, stat err=%v", nestedWT, err)
	}
	if _, err := os.Stat(filepath.Join(externalRepo, "work.txt")); err != nil {
		t.Fatalf("expected external repo to remain intact: %v", err)
	}

	entries := statusEntries(t, repoDir, homeDir)
	if len(entries) != 1 || entries[0].Status != "available" {
		t.Fatalf("expected slot to be available after return --force, got %+v", entries)
	}
}

func TestReturnWithoutForceLeavesUntrackedNestedRepo(t *testing.T) {
	repoDir, homeDir := setupTestRepo(t)

	lease := acquireLeaseJSON(t, repoDir, homeDir, "nested-plain")
	nestedDir := filepath.Join(lease.Path, "nested-repo")
	initNestedGitRepo(t, nestedDir)

	ret := exec.Command(treehouseBin, "return", lease.Path)
	ret.Dir = repoDir
	ret.Env = buildEnv(homeDir)
	ret.Stdin = strings.NewReader("y\n")
	var errBuf bytes.Buffer
	ret.Stderr = &errBuf
	if err := ret.Run(); err != nil {
		t.Fatalf("plain return failed: %v\n%s", err, errBuf.String())
	}

	if _, err := os.Stat(filepath.Join(nestedDir, "work.txt")); err != nil {
		t.Fatalf("expected plain return without --force to preserve untracked nested repo: %v", err)
	}
}

func TestReturnAllForceRemovesUntrackedNestedRepo(t *testing.T) {
	repoDir, homeDir := setupTestRepo(t)

	lease := acquireLeaseJSON(t, repoDir, homeDir, "nested-all-force")
	nestedDir := filepath.Join(lease.Path, "nested-repo")
	initNestedGitRepo(t, nestedDir)

	_, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "return", "--all", "--force")
	if code != 0 {
		t.Fatalf("return --all --force failed (code %d): %s", code, stderr)
	}

	if _, err := os.Stat(nestedDir); !os.IsNotExist(err) {
		t.Fatalf("expected return --all --force to remove untracked nested repo %s, stat err=%v", nestedDir, err)
	}

	entries := statusEntries(t, repoDir, homeDir)
	if len(entries) != 1 || entries[0].Status != "available" {
		t.Fatalf("expected slot to be available after return --all --force, got %+v", entries)
	}
}
