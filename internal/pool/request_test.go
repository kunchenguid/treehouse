package pool

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kunchenguid/treehouse/v3/internal/process"
)

func getRequest(t *testing.T, repo, dir string, hooks ...string) (LeaseInfo, error) {
	t.Helper()
	request, err := BeginLeaseRequest(dir, "build")
	if err != nil {
		t.Fatal(err)
	}
	defer request.Close()
	return AcquireLeaseInfoWithOptions(repo, dir, 2, hooks, "worker", AcquireOptions{Request: request, SkipFetch: true, StrictHooks: true})
}

func TestLeaseRequestScope(t *testing.T) {
	a, b, dir := setupSharedClonePool(t)
	first, err := getRequest(t, a, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := getRequest(t, b, dir); err == nil || !strings.Contains(err.Error(), "clone") {
		t.Fatalf("different clone in same pool: %v", err)
	}
	other, err := getRequest(t, a, filepath.Join(t.TempDir(), "pool"))
	if err != nil || other.LeaseID == first.LeaseID {
		t.Fatalf("different pool: %+v %v", other, err)
	}
	// A missing registration must not turn a retry into a new allocation,
	// even after another command has healed the pool.
	if err := os.Rename(first.Path, first.Path+"-moved"); err != nil {
		t.Fatal(err)
	}
	if _, err := List(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := getRequest(t, a, dir); err == nil {
		t.Fatal("replaced a missing slot")
	}
}

func TestLeaseRequestStrictRetry(t *testing.T) {
	repo, dir := setupRepo(t)
	_, err := getRequest(t, repo, dir, "exit 1")
	var failed *StrictHookError
	if !errors.As(err, &failed) {
		t.Fatalf("want strict hook failure: %v", err)
	}
	original := findProcessesInWorktree
	t.Cleanup(func() { findProcessesInWorktree = original })
	findProcessesInWorktree = func(string) ([]process.ProcessInfo, error) { return nil, errors.New("scan failed") }
	if _, err := getRequest(t, repo, dir); err == nil || !strings.Contains(err.Error(), "scan failed") {
		t.Fatalf("unverifiable slot: %v", err)
	}
	findProcessesInWorktree = func(string) ([]process.ProcessInfo, error) { return []process.ProcessInfo{{PID: 42}}, nil }
	if _, err := getRequest(t, repo, dir); err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("busy slot: %v", err)
	}
	findProcessesInWorktree = func(string) ([]process.ProcessInfo, error) { return nil, nil }
	retry, err := getRequest(t, repo, dir, "echo ok")
	if err != nil || retry.Path != failed.Path || retry.LeaseID != failed.LeaseID {
		t.Fatalf("retry %+v after %+v: %v", retry, failed, err)
	}
}

func TestLeaseRequestBeforeReset(t *testing.T) {
	repo, dir := setupRepo(t)
	path := idleSlots(t, repo, dir, 1)[0]
	// Move the base forward and inspect the first durable request write.
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("ahead"), 0644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "commit", "-am", "ahead")
	scanDuringCheck(t, func(int) []process.ProcessInfo { return nil })
	original := writeState
	t.Cleanup(func() { writeState = original })
	var reserved string
	writeState = func(poolDir string, s State) error {
		if err := original(poolDir, s); err != nil {
			return err
		}
		if reserved == "" && s.Worktrees[0].Request != nil {
			reserved = s.Worktrees[0].LeaseID
			if data, err := os.ReadFile(filepath.Join(path, "README.md")); err != nil || strings.TrimSpace(string(data)) != "hi" {
				t.Fatalf("reservation came after reset: %q %v", data, err)
			}
		}
		return nil
	}
	lease, err := getRequest(t, repo, dir)
	if err != nil || reserved == "" || reserved != lease.LeaseID || lease.Path != path {
		t.Fatalf("reservation %q, got %+v, %v", reserved, lease, err)
	}
	if data, err := os.ReadFile(filepath.Join(path, "README.md")); err != nil || string(data) != "ahead" {
		t.Fatalf("no reset: %q %v", data, err)
	}
}

func TestLeaseRequestGuard(t *testing.T) {
	poolDir := t.TempDir()
	a, err := BeginLeaseRequest(poolDir, "a")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if duplicate, err := BeginLeaseRequest(poolDir, "a"); err == nil {
		duplicate.Close()
		t.Fatal("concurrent request admitted")
	}
	b, err := BeginLeaseRequest(poolDir, "b")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	a.Close()
	retry, err := BeginLeaseRequest(poolDir, "a")
	if err != nil {
		t.Fatal(err)
	}
	retry.Close()
}

func TestLeaseRequestRejectsJJ(t *testing.T) {
	repo, dir := setupRepo(t)
	t.Setenv("TREEHOUSE_VCS", "jj")
	if err := os.Mkdir(filepath.Join(repo, ".jj"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := getRequest(t, repo, dir); err == nil || !strings.Contains(err.Error(), "git backend") {
		t.Fatalf("jj request: %v", err)
	}
}

func TestLeaseRequestLostState(t *testing.T) {
	repo, dir := setupRepo(t)
	lease, err := getRequest(t, repo, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stateFilePath(dir), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := getRequest(t, repo, dir); err == nil || !strings.Contains(err.Error(), "recovered state") {
		t.Fatalf("lost state: %v", err)
	}
	if data, err := os.ReadFile(stateFilePath(dir)); err != nil || string(data) != "{" {
		t.Fatalf("retry rewrote state: %s %v", data, err)
	}
	if _, err := os.Stat(lease.Path); err != nil {
		t.Fatal(err)
	}
}

// A worktree add that outlived Treehouse is visible only in the repository
// until it creates the slot directory.
func TestLeaseRequestWaitsForGit(t *testing.T) {
	repo, _ := setupRepo(t)
	if err := noGitRunning(repo); err != nil {
		t.Fatal(err)
	}
	git := exec.Command("git", "cat-file", "--batch")
	git.Dir = repo
	stdin, err := git.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := git.Start(); err != nil {
		t.Fatal(err)
	}
	err = noGitRunning(repo)
	stdin.Close()
	if waitErr := git.Wait(); waitErr != nil {
		t.Fatal(waitErr)
	}
	if err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("missed a live git: %v", err)
	}
}

func TestLeaseRequestRefusesSharedPath(t *testing.T) {
	repo, dir := setupRepo(t)
	lease, err := getRequest(t, repo, dir)
	if err != nil {
		t.Fatal(err)
	}
	state, err := ReadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{lease.Path, strings.ToUpper(lease.Path), filepath.Join(lease.Path, "nested")} {
		both := state
		both.Worktrees = append(both.Worktrees[:1:1], WorktreeEntry{Name: "2", Path: path, Leased: true, LeaseID: "other"})
		if err := WriteState(dir, both); err != nil {
			t.Fatal(err)
		}
		if _, err := getRequest(t, repo, dir); err == nil || !strings.Contains(err.Error(), "same path") {
			t.Fatalf("shared %s: %v", path, err)
		}
	}
}
