package gitvcs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRepoRootFromCommonGitDirHandlesForwardSlashPath(t *testing.T) {
	root, ok := repoRootFromCommonGitDir("C:/Users/runner/AppData/Local/Temp/repo/.git")
	if !ok {
		t.Fatal("expected .git common dir to resolve to a repo root")
	}

	want := filepath.Clean(filepath.FromSlash("C:/Users/runner/AppData/Local/Temp/repo"))
	if root != want {
		t.Fatalf("expected repo root %q, got %q", want, root)
	}
}

func TestGetDefaultBranchFromDetachedLinkedWorktreeUsesMainRepoHead(t *testing.T) {
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	wtPath := filepath.Join(base, "worktree")

	mustGit(t, "", "init", "--initial-branch=main", repoDir)
	mustGit(t, repoDir, "config", "user.email", "test@test.com")
	mustGit(t, repoDir, "config", "user.name", "Test")
	mustGit(t, repoDir, "config", "init.defaultBranch", "wrong")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repoDir, "add", ".")
	mustGit(t, repoDir, "commit", "-m", "initial")
	mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")

	branch, err := GetDefaultBranch(wtPath)
	if err != nil {
		t.Fatalf("GetDefaultBranch failed: %v", err)
	}
	if branch != "main" {
		t.Fatalf("expected default branch main from main repo HEAD, got %q", branch)
	}
}

func TestFindMainRepoRootFromLinkedWorktree(t *testing.T) {
	base := t.TempDir()
	base, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	repoDir := filepath.Join(base, "repo")
	wtPath := filepath.Join(base, "worktree")

	mustGit(t, "", "init", "--initial-branch=main", repoDir)
	mustGit(t, repoDir, "config", "user.email", "test@test.com")
	mustGit(t, repoDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repoDir, "add", ".")
	mustGit(t, repoDir, "commit", "-m", "initial")
	mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")

	mainRoot, err := FindMainRepoRootFrom(wtPath)
	if err != nil {
		t.Fatalf("FindMainRepoRootFrom failed: %v", err)
	}
	if mainRoot != repoDir {
		t.Fatalf("expected main repo root %s, got %s", repoDir, mainRoot)
	}
}

func TestRemoveCleanWorktreeRejectsDirtyWorktree(t *testing.T) {
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	wtPath := filepath.Join(base, "worktree")

	mustGit(t, "", "init", "--initial-branch=main", repoDir)
	mustGit(t, repoDir, "config", "user.email", "test@test.com")
	mustGit(t, repoDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repoDir, "add", ".")
	mustGit(t, repoDir, "commit", "-m", "initial")
	mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")

	dirtyPath := filepath.Join(wtPath, "uncommitted.txt")
	if err := os.WriteFile(dirtyPath, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := RemoveCleanWorktree(repoDir, wtPath); err == nil {
		t.Fatal("expected clean worktree removal to reject dirty worktree")
	}
	if _, err := os.Stat(dirtyPath); err != nil {
		t.Fatalf("expected dirty worktree to remain: %v", err)
	}
}

func TestIsHeadMergedIntoRef(t *testing.T) {
	tests := []struct {
		name                   string
		ordinaryMerge          bool
		squashMerge            bool
		laterUnrelated         bool
		targetFeatureContent   string
		emptyFeatureCommit     bool
		revertedFeatureContent bool
		wantMerged             bool
	}{
		{name: "ordinary ancestry merge", ordinaryMerge: true, wantMerged: true},
		{name: "squash merge", squashMerge: true, wantMerged: true},
		{name: "squash merge followed by unrelated target commit", squashMerge: true, laterUnrelated: true, wantMerged: true},
		{name: "squash merge missing final feature content", squashMerge: true, targetFeatureContent: "one\n", wantMerged: false},
		{name: "unique unmerged content", wantMerged: false},
		{name: "empty feature commit", emptyFeatureCommit: true, wantMerged: false},
		{name: "feature content fully reverted", revertedFeatureContent: true, wantMerged: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoDir := t.TempDir()
			mustGit(t, "", "init", "--initial-branch=main", repoDir)
			mustGit(t, repoDir, "config", "user.email", "test@test.com")
			mustGit(t, repoDir, "config", "user.name", "Test")

			if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("base\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			mustGit(t, repoDir, "add", ".")
			mustGit(t, repoDir, "commit", "-m", "initial")
			mustGit(t, repoDir, "checkout", "-b", "feature")

			switch {
			case tt.emptyFeatureCommit:
				mustGit(t, repoDir, "commit", "--allow-empty", "-m", "empty feature commit")
			case tt.revertedFeatureContent:
				if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("feature\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				mustGit(t, repoDir, "commit", "-am", "feature change")
				if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("base\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				mustGit(t, repoDir, "commit", "-am", "revert feature change")
			default:
				if err := os.WriteFile(filepath.Join(repoDir, "feature.txt"), []byte("one\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				mustGit(t, repoDir, "add", "feature.txt")
				mustGit(t, repoDir, "commit", "-m", "feature one")
				if err := os.WriteFile(filepath.Join(repoDir, "feature.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				mustGit(t, repoDir, "commit", "-am", "feature two")
			}

			mustGit(t, repoDir, "checkout", "main")
			switch {
			case tt.ordinaryMerge:
				mustGit(t, repoDir, "merge", "--no-ff", "feature", "-m", "merge feature")
			case tt.squashMerge:
				mustGit(t, repoDir, "merge", "--squash", "feature")
				if tt.targetFeatureContent != "" {
					if err := os.WriteFile(filepath.Join(repoDir, "feature.txt"), []byte(tt.targetFeatureContent), 0o644); err != nil {
						t.Fatal(err)
					}
					mustGit(t, repoDir, "add", "feature.txt")
				}
				mustGit(t, repoDir, "commit", "-m", "squash feature")
			}
			if tt.laterUnrelated {
				if err := os.WriteFile(filepath.Join(repoDir, "unrelated.txt"), []byte("later\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				mustGit(t, repoDir, "add", "unrelated.txt")
				mustGit(t, repoDir, "commit", "-m", "unrelated target change")
			}
			mustGit(t, repoDir, "checkout", "feature")

			merged, err := IsHeadMergedIntoRef(repoDir, "refs/heads/main")
			if err != nil {
				t.Fatalf("IsHeadMergedIntoRef failed: %v", err)
			}
			if merged != tt.wantMerged {
				t.Fatalf("expected merged=%t, got %t", tt.wantMerged, merged)
			}
		})
	}
}

func TestIsHeadMergedIntoRefFailsClosedWhenTargetCannotBeVerified(t *testing.T) {
	repoDir := t.TempDir()
	mustGit(t, "", "init", "--initial-branch=main", repoDir)
	mustGit(t, repoDir, "config", "user.email", "test@test.com")
	mustGit(t, repoDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repoDir, "add", ".")
	mustGit(t, repoDir, "commit", "-m", "initial")

	if _, err := IsHeadMergedIntoRef(repoDir, "refs/heads/missing"); err == nil {
		t.Fatal("expected merge verification error for missing target ref")
	}
}

func TestIsWorktreeSafeToReset(t *testing.T) {
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	wtPath := filepath.Join(base, "worktree")

	mustGit(t, "", "init", "--initial-branch=main", repoDir)
	mustGit(t, repoDir, "config", "user.email", "test@test.com")
	mustGit(t, repoDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repoDir, "add", ".")
	mustGit(t, repoDir, "commit", "-m", "initial")
	mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")

	// At base: resetting discards nothing, so it is safe.
	safe, _, _, err := IsWorktreeSafeToReset(wtPath, "main")
	if err != nil {
		t.Fatalf("IsWorktreeSafeToReset at base: %v", err)
	}
	if !safe {
		t.Fatal("expected a worktree at base to be safe to reset")
	}

	// Ahead of base: resetting would discard the commit, so it is not safe.
	if err := os.WriteFile(filepath.Join(wtPath, "unlanded.txt"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, wtPath, "add", "unlanded.txt")
	mustGit(t, wtPath, "commit", "-m", "unlanded work")

	safe, _, _, err = IsWorktreeSafeToReset(wtPath, "main")
	if err != nil {
		t.Fatalf("IsWorktreeSafeToReset ahead of base: %v", err)
	}
	if safe {
		t.Fatal("expected a worktree ahead of base to be refused")
	}
}

func TestResetWorktreeUsesCommitVerifiedBySafetyCheck(t *testing.T) {
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	wtPath := filepath.Join(base, "worktree")

	mustGit(t, "", "init", "--initial-branch=main", repoDir)
	mustGit(t, repoDir, "config", "user.email", "test@test.com")
	mustGit(t, repoDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repoDir, "add", ".")
	mustGit(t, repoDir, "commit", "-m", "initial")
	mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")

	safe, resetRef, head, err := IsWorktreeSafeToReset(wtPath, "main")
	if err != nil {
		t.Fatalf("IsWorktreeSafeToReset: %v", err)
	}
	if !safe {
		t.Fatal("expected worktree at base to be safe to reset")
	}

	if err := os.WriteFile(filepath.Join(repoDir, "advanced.txt"), []byte("new base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repoDir, "add", "advanced.txt")
	mustGit(t, repoDir, "commit", "-m", "advance main")

	if err := ResetWorktreeToRef(wtPath, resetRef, head, true); err != nil {
		t.Fatalf("ResetWorktreeToRef: %v", err)
	}
	got, err := runGit(wtPath, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve reset HEAD: %v", err)
	}
	if got != resetRef {
		t.Fatalf("reset targeted %s, want verified commit %s", got, resetRef)
	}
	if _, err := os.Stat(filepath.Join(wtPath, "README.md")); err != nil {
		t.Fatalf("expected committed work to remain: %v", err)
	}
}

func TestResetWorktreeToRefMovesHeadOnEveryRefFormat(t *testing.T) {
	for _, format := range refFormats {
		t.Run(format, func(t *testing.T) {
			base := t.TempDir()
			repoDir := filepath.Join(base, "repo")
			wtPath := filepath.Join(base, "worktree")
			initRepoWithFormat(t, repoDir, refFormatInitFlag(t, format))
			mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")
			commitFile(t, repoDir, "advanced.txt", "advance main")

			safe, resetRef, head, err := IsWorktreeSafeToReset(wtPath, "main")
			if err != nil {
				t.Fatalf("IsWorktreeSafeToReset: %v", err)
			}
			if !safe || resetRef == head {
				t.Fatalf("expected a safe worktree behind its base, got safe=%v head=%s base=%s", safe, head, resetRef)
			}

			if err := ResetWorktreeToRef(wtPath, resetRef, head, true); err != nil {
				t.Fatalf("ResetWorktreeToRef: %v", err)
			}
			if got, _ := runGit(wtPath, "rev-parse", "HEAD"); got != resetRef {
				t.Fatalf("HEAD = %s, want the base %s", got, resetRef)
			}
			if status, _ := runGit(wtPath, "status", "--porcelain", "--untracked-files=all"); status != "" {
				t.Fatalf("expected a clean worktree on the base, got %q", status)
			}
		})
	}
}

func TestResetWorktreeDetachesWithoutMovingTheCheckedOutBranch(t *testing.T) {
	for _, format := range refFormats {
		t.Run(format, func(t *testing.T) {
			base := t.TempDir()
			repoDir := filepath.Join(base, "repo")
			wtPath := filepath.Join(base, "worktree")
			initRepoWithFormat(t, repoDir, refFormatInitFlag(t, format))
			mustGit(t, repoDir, "worktree", "add", "-b", "work", wtPath, "main")
			workTip := commitFile(t, wtPath, "work.txt", "work")
			mainTip := commitFile(t, repoDir, "advanced.txt", "advance main")

			if err := ResetWorktree(wtPath, "main"); err != nil {
				t.Fatalf("ResetWorktree: %v", err)
			}
			if got, _ := runGit(wtPath, "rev-parse", "HEAD"); got != mainTip {
				t.Fatalf("HEAD = %s, want main %s", got, mainTip)
			}
			if ref, err := runGit(wtPath, "symbolic-ref", "-q", "HEAD"); err == nil {
				t.Fatalf("expected a detached HEAD, still on %s", ref)
			}
			if got, _ := runGit(repoDir, "rev-parse", "work"); got != workTip {
				t.Fatalf("branch work = %s, want it left at %s", got, workTip)
			}
		})
	}
}

func TestPreparedHeadUpdateRefusesConcurrentCommitsUntilCommitted(t *testing.T) {
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	wtPath := filepath.Join(base, "worktree")
	initRepoWithFormat(t, repoDir, refFormatInitFlag(t, "reftable"))
	mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")
	head, err := runGit(wtPath, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve HEAD: %v", err)
	}
	target := commitFile(t, repoDir, "advanced.txt", "advance main")

	update, err := prepareHeadUpdate(wtPath, target, head)
	if err != nil {
		t.Fatalf("prepareHeadUpdate: %v", err)
	}
	defer update.abort()
	if _, err := runGit(wtPath, "commit", "--allow-empty", "-m", "concurrent"); err == nil {
		t.Fatal("expected a commit to be refused while the HEAD update is prepared")
	}
	if err := update.commit(); err != nil {
		t.Fatalf("commit HEAD update: %v", err)
	}
	if got, _ := runGit(wtPath, "rev-parse", "HEAD"); got != target {
		t.Fatalf("HEAD = %s, want %s", got, target)
	}
}

// A git older than 2.27 has no update-ref transaction verbs, and until 2.34 the
// protocol could deadlock; a files-storage reset must not depend on it.
func TestResetWorktreeToRefOnFilesStorageNeedsNoUpdateRefTransaction(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the git wrapper is a POSIX shell script")
	}
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	wtPath := filepath.Join(base, "worktree")
	initRepoWithFormat(t, repoDir, refFormatInitFlag(t, "files"))
	mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")
	commitFile(t, repoDir, "advanced.txt", "advance main")
	safe, resetRef, head, err := IsWorktreeSafeToReset(wtPath, "main")
	if err != nil || !safe {
		t.Fatalf("IsWorktreeSafeToReset: safe=%v err=%v", safe, err)
	}

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\nfor a in \"$@\"; do\n  [ \"$a\" = update-ref ] && { echo 'fatal: unknown command: start' >&2; exit 128; }\ndone\nexec '%s' \"$@\"\n", realGit)
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := ResetWorktreeToRef(wtPath, resetRef, head, true); err != nil {
		t.Fatalf("ResetWorktreeToRef with a git lacking update-ref transactions: %v", err)
	}
	if got, _ := runGit(wtPath, "rev-parse", "HEAD"); got != resetRef {
		t.Fatalf("HEAD = %s, want the base %s", got, resetRef)
	}
	if status, _ := runGit(wtPath, "status", "--porcelain", "--untracked-files=all"); status != "" {
		t.Fatalf("expected a clean worktree on the base, got %q", status)
	}
}

func TestResetWorktreeToRefRunsNoReferenceTransactionHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook fixture is a shell script")
	}
	for _, format := range refFormats {
		t.Run(format, func(t *testing.T) {
			base := t.TempDir()
			repoDir := filepath.Join(base, "repo")
			wtPath := filepath.Join(base, "worktree")
			initRepoWithFormat(t, repoDir, refFormatInitFlag(t, format))
			mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")
			commitFile(t, repoDir, "advanced.txt", "advance main")
			hooksDir, err := runGit(repoDir, "rev-parse", "--path-format=absolute", "--git-path", "hooks")
			if err != nil {
				t.Fatalf("resolve hooks dir: %v", err)
			}
			if err := os.MkdirAll(hooksDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(hooksDir, "reference-transaction"), []byte("#!/bin/sh\necho ran > hook-ran.txt\n"), 0o755); err != nil {
				t.Fatal(err)
			}

			safe, resetRef, head, err := IsWorktreeSafeToReset(wtPath, "main")
			if err != nil || !safe {
				t.Fatalf("IsWorktreeSafeToReset: safe=%v err=%v", safe, err)
			}
			if err := ResetWorktreeToRef(wtPath, resetRef, head, true); err != nil {
				t.Fatalf("ResetWorktreeToRef: %v", err)
			}
			if got, _ := runGit(wtPath, "rev-parse", "HEAD"); got != resetRef {
				t.Fatalf("HEAD = %s, want the base %s", got, resetRef)
			}
			if _, err := os.Stat(filepath.Join(wtPath, "hook-ran.txt")); !os.IsNotExist(err) {
				t.Fatalf("reset ran the reference-transaction hook: %v", err)
			}
		})
	}
}

func TestResetWorktreeToRefRefusesWhenHeadChanged(t *testing.T) {
	for _, format := range refFormats {
		t.Run(format, func(t *testing.T) {
			wtPath, resetRef, head := setupSafeResetWorktree(t, refFormatInitFlag(t, format))

			// Concurrent committed work after the safety check: HEAD is no longer the
			// one whose ancestry was verified, so the reset must refuse.
			changed := commitFile(t, wtPath, "unlanded.txt", "unlanded after check")

			if err := ResetWorktreeToRef(wtPath, resetRef, head, true); err == nil {
				t.Fatal("expected ResetWorktreeToRef to refuse after HEAD changed")
			}
			got, err := runGit(wtPath, "rev-parse", "HEAD")
			if err != nil {
				t.Fatalf("resolve preserved HEAD: %v", err)
			}
			if got != changed {
				t.Fatalf("expected unlanded HEAD %s preserved, got %s", changed, got)
			}
			if _, err := os.Stat(filepath.Join(wtPath, "unlanded.txt")); err != nil {
				t.Fatalf("expected concurrent commit preserved on disk: %v", err)
			}
		})
	}
}

func TestResetWorktreeToRefRefusesWhenHeadLockHeld(t *testing.T) {
	wtPath, resetRef, head := setupSafeResetWorktree(t, refFormatInitFlag(t, "files"))

	headPath, err := gitPath(wtPath, "HEAD")
	if err != nil {
		t.Fatalf("resolve HEAD path: %v", err)
	}
	lockPath := headPath + ".lock"
	lf, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		t.Fatalf("create HEAD.lock: %v", err)
	}
	defer func() {
		_ = lf.Close()
		_ = os.Remove(lockPath)
	}()

	if err := ResetWorktreeToRef(wtPath, resetRef, head, true); err == nil {
		t.Fatal("expected ResetWorktreeToRef to refuse when git HEAD.lock is held")
	}
	got, err := runGit(wtPath, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve preserved HEAD: %v", err)
	}
	if got != head {
		t.Fatalf("expected HEAD %s preserved under HEAD.lock, got %s", head, got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "commit", "--allow-empty", "-m", "concurrent")
	cmd.Dir = wtPath
	if err := cmd.Run(); err == nil {
		t.Fatal("expected git commit to honor an existing HEAD.lock")
	}
	if got, err := runGit(wtPath, "rev-parse", "HEAD"); err != nil {
		t.Fatalf("resolve HEAD after concurrent commit: %v", err)
	} else if got != head {
		t.Fatalf("expected git commit not to move HEAD while locked, got %s", got)
	}
}

func TestResetWorktreeToRefRefusesWhenDirtyAfterSafetyCheck(t *testing.T) {
	cases := []struct {
		name  string
		dirty func(t *testing.T, wtPath string) (keepPath, keepContents string)
	}{
		{
			name: "untracked file",
			dirty: func(t *testing.T, wtPath string) (string, string) {
				path := filepath.Join(wtPath, "scratch.txt")
				if err := os.WriteFile(path, []byte("keep\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return path, "keep\n"
			},
		},
		{
			name: "tracked modification",
			dirty: func(t *testing.T, wtPath string) (string, string) {
				path := filepath.Join(wtPath, "README.md")
				if err := os.WriteFile(path, []byte("changed\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return path, "changed\n"
			},
		},
		{
			name: "index update",
			dirty: func(t *testing.T, wtPath string) (string, string) {
				path := filepath.Join(wtPath, "staged.txt")
				if err := os.WriteFile(path, []byte("keep\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				mustGit(t, wtPath, "add", "staged.txt")
				return path, "keep\n"
			},
		},
	}
	for _, format := range refFormats {
		for _, tc := range cases {
			t.Run(format+"/"+tc.name, func(t *testing.T) {
				wtPath, resetRef, head := setupSafeResetWorktree(t, refFormatInitFlag(t, format))
				keepPath, keepContents := tc.dirty(t, wtPath)
				err := ResetWorktreeToRef(wtPath, resetRef, head, true)
				if err == nil {
					t.Fatal("expected ResetWorktreeToRef to refuse after the tree became dirty")
				}
				if !strings.Contains(err.Error(), "became dirty after safety check") {
					t.Fatalf("expected dirty-after-check error, got %v", err)
				}

				got, err := runGit(wtPath, "rev-parse", "HEAD")
				if err != nil {
					t.Fatalf("resolve preserved HEAD: %v", err)
				}
				if got != head {
					t.Fatalf("expected HEAD %s preserved, got %s", head, got)
				}
				contents, err := os.ReadFile(keepPath)
				if err != nil {
					t.Fatalf("expected concurrent uncommitted work preserved on disk: %v", err)
				}
				if string(contents) != keepContents {
					t.Fatalf("expected %q preserved, got %q", keepContents, contents)
				}
			})
		}
	}
}

func TestResetWorktreeToRefDiscardsDirtyWithoutRequireClean(t *testing.T) {
	for _, format := range refFormats {
		t.Run(format, func(t *testing.T) {
			wtPath, resetRef, head := setupSafeResetWorktree(t, refFormatInitFlag(t, format))
			scratch := filepath.Join(wtPath, "scratch.txt")
			if err := os.WriteFile(scratch, []byte("discard\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			if err := ResetWorktreeToRef(wtPath, resetRef, head, false); err != nil {
				t.Fatalf("ResetWorktreeToRef without requireClean: %v", err)
			}
			got, err := runGit(wtPath, "rev-parse", "HEAD")
			if err != nil {
				t.Fatalf("resolve reset HEAD: %v", err)
			}
			if got != resetRef {
				t.Fatalf("reset targeted %s, want %s", got, resetRef)
			}
			if _, err := os.Stat(scratch); !os.IsNotExist(err) {
				t.Fatal("expected return-path reset to discard uncommitted work")
			}
		})
	}
}

func TestForceResetWorktreeRemovesNestedRepoAndPreservesSubmoduleAndIgnored(t *testing.T) {
	base := t.TempDir()
	subSrc := filepath.Join(base, "sub-src")
	initRepoWithFormat(t, subSrc, "")

	repoDir := filepath.Join(base, "repo")
	initRepoWithFormat(t, repoDir, "")
	if err := os.WriteFile(filepath.Join(repoDir, ".gitignore"), []byte("ignored.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repoDir, "add", ".gitignore")
	mustGit(t, repoDir, "commit", "-m", "add gitignore")
	mustGit(t, repoDir, "-c", "protocol.file.allow=always", "submodule", "add", subSrc, "sub")
	mustGit(t, repoDir, "commit", "-m", "add submodule")

	wtPath := filepath.Join(base, "worktree")
	mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")
	mustGit(t, wtPath, "-c", "protocol.file.allow=always", "submodule", "update", "--init")

	nestedRepo := filepath.Join(wtPath, "nested-repo")
	initRepoWithFormat(t, nestedRepo, "")
	ignoredFile := filepath.Join(wtPath, "ignored.log")
	if err := os.WriteFile(ignoredFile, []byte("keep ignored\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	scratchFile := filepath.Join(wtPath, "scratch.txt")
	if err := os.WriteFile(scratchFile, []byte("discard\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Plain reset keeps -fd: removes normal untracked files, preserves nested repo,
	// tracked submodule, and ignored files.
	if err := ResetWorktreeWithSeededPaths(wtPath, "main", nil); err != nil {
		t.Fatalf("ResetWorktreeWithSeededPaths: %v", err)
	}
	if _, err := os.Stat(scratchFile); !os.IsNotExist(err) {
		t.Fatal("expected plain reset to remove normal untracked file")
	}
	if _, err := os.Stat(filepath.Join(nestedRepo, "README.md")); err != nil {
		t.Fatalf("expected plain reset to preserve untracked nested repo: %v", err)
	}
	if _, err := os.Stat(ignoredFile); err != nil {
		t.Fatalf("expected plain reset to preserve ignored file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wtPath, "sub", "README.md")); err != nil {
		t.Fatalf("expected plain reset to preserve tracked submodule: %v", err)
	}

	// Forced reset uses -ffd: removes untracked nested repo and normal untracked files,
	// while still preserving ignored files and tracked submodules.
	if err := os.WriteFile(scratchFile, []byte("discard again\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ForceResetWorktreeWithSeededPaths(wtPath, "main", nil); err != nil {
		t.Fatalf("ForceResetWorktreeWithSeededPaths: %v", err)
	}
	if _, err := os.Stat(nestedRepo); !os.IsNotExist(err) {
		t.Fatalf("expected forced reset to remove untracked nested repo, stat err=%v", err)
	}
	if _, err := os.Stat(scratchFile); !os.IsNotExist(err) {
		t.Fatal("expected forced reset to remove normal untracked file")
	}
	if _, err := os.Stat(ignoredFile); err != nil {
		t.Fatalf("expected forced reset to preserve ignored file (no -x): %v", err)
	}
	if _, err := os.Stat(filepath.Join(wtPath, "sub", "README.md")); err != nil {
		t.Fatalf("expected forced reset to preserve tracked submodule: %v", err)
	}
	dirty, err := IsDirty(wtPath)
	if err != nil {
		t.Fatalf("IsDirty: %v", err)
	}
	if dirty {
		t.Fatal("expected worktree to be clean after forced reset")
	}
}

func setupSafeResetWorktree(t *testing.T, initFlag string) (wtPath, resetRef, head string) {
	t.Helper()
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	wtPath = filepath.Join(base, "worktree")
	initRepoWithFormat(t, repoDir, initFlag)
	mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")

	safe, resetRef, head, err := IsWorktreeSafeToReset(wtPath, "main")
	if err != nil {
		t.Fatalf("IsWorktreeSafeToReset: %v", err)
	}
	if !safe {
		t.Fatal("expected worktree at base to be safe to reset")
	}
	return wtPath, resetRef, head
}

func TestSeedWorktreeUsesGitExcludePatterns(t *testing.T) {
	tests := []struct {
		name     string
		manifest string
		want     []string
		notWant  []string
	}{
		{
			name:     "wildcard",
			manifest: "*.env\n",
			want:     []string{".env", "nested/app.env"},
			notWant:  []string{"app.txt"},
		},
		{
			name:     "negation",
			manifest: "*.env\n!important.env\n",
			want:     []string{"app.env"},
			notWant:  []string{"important.env"},
		},
		{
			name:     "anchored",
			manifest: "/root.env\n",
			want:     []string{"root.env"},
			notWant:  []string{"nested/root.env"},
		},
		{
			name:     "directory",
			manifest: "config/\n",
			want:     []string{"config/dev/settings.json"},
			notWant:  []string{"other/settings.json"},
		},
		{
			name:     "double star",
			manifest: "build/**/cache/*.json\n",
			want:     []string{"build/cache/a.json", "build/one/two/cache/b.json"},
			notWant:  []string{"build/one/data.json"},
		},
		{
			name:     "escaped leading marker",
			manifest: "\\!literal\n\\#literal\n",
			want:     []string{"!literal", "#literal"},
			notWant:  []string{"literal"},
		},
		{
			name:     "spaces and comments",
			manifest: "# ignored comment\nname with space\n",
			want:     []string{"name with space"},
			notWant:  []string{"ignored comment"},
		},
	}

	allFiles := []string{
		".env", "nested/app.env", "app.txt", "app.env", "important.env",
		"root.env", "nested/root.env", "config/dev/settings.json",
		"other/settings.json", "build/cache/a.json",
		"build/one/two/cache/b.json", "build/one/data.json",
		"!literal", "#literal", "literal", "name with space", "ignored comment",
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, worktree := setupSeedWorktree(t, tt.manifest)
			for _, name := range allFiles {
				writeTestFile(t, repo, name, name+"\n")
			}

			if err := SeedWorktree(repo, worktree, nil); err != nil {
				t.Fatal(err)
			}
			for _, name := range tt.want {
				assertTestFile(t, worktree, name, name+"\n")
			}
			for _, name := range tt.notWant {
				if _, err := os.Lstat(filepath.Join(worktree, filepath.FromSlash(name))); !os.IsNotExist(err) {
					t.Fatalf("%s was unexpectedly seeded: %v", name, err)
				}
			}
		})
	}
}

func TestSeedWorktreeCopiesOnlyManifestSelections(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "selected.env\n")
	writeTestFile(t, repo, ".gitignore", "*.env\n*.secret\n")
	mustGit(t, repo, "add", "-f", ".gitignore")
	mustGit(t, repo, "commit", "-m", "narrow ignored files")
	writeTestFile(t, repo, "selected.env", "selected\n")
	writeTestFile(t, repo, "unrelated.secret", "secret\n")

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	assertTestFile(t, worktree, "selected.env", "selected\n")
	if _, err := os.Lstat(filepath.Join(worktree, "unrelated.secret")); !os.IsNotExist(err) {
		t.Fatalf("unselected ignored file was unexpectedly seeded: %v", err)
	}
}

func TestSeedWorktreeDoesNotCopyManifestSelectedUnignoredFile(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "selected.env\ncredentials.txt\n")
	writeTestFile(t, repo, ".gitignore", "*.env\n")
	mustGit(t, repo, "add", "-f", ".gitignore")
	mustGit(t, repo, "commit", "-m", "narrow ignored files")
	writeTestFile(t, repo, "selected.env", "selected\n")
	writeTestFile(t, repo, "credentials.txt", "credentials\n")

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	assertTestFile(t, worktree, "selected.env", "selected\n")
	if _, err := os.Lstat(filepath.Join(worktree, "credentials.txt")); !os.IsNotExist(err) {
		t.Fatalf("unignored file was unexpectedly seeded: %v", err)
	}
}

func TestSeedWorktreeFlattensSourceSymlink(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "linked.env\n")
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("secret contents\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "linked.env")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	seeded := filepath.Join(worktree, "linked.env")
	if info, err := os.Lstat(seeded); err != nil {
		t.Fatal(err)
	} else if info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("source symlink was recreated in the worktree")
	}
	assertTestFile(t, worktree, "linked.env", outside)
}

func TestSeedWorktreePreservesPrivatePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose Unix permission bits")
	}
	repo, worktree := setupSeedWorktree(t, "private.env\n")
	source := filepath.Join(repo, "private.env")
	if err := os.WriteFile(source, []byte("private\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(worktree, "private.env"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("seeded permissions = %o, want 600", got)
	}
}

func TestSeedWorktreeDoesNotExecuteGitFilters(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test filter command uses a Unix shell")
	}
	repo, worktree := setupSeedWorktree(t, "filtered.env\n")
	marker := filepath.Join(t.TempDir(), "filter-ran")
	writeTestFile(t, repo, ".gitattributes", "*.env filter=seed-test\n")
	mustGit(t, repo, "add", "-f", ".gitattributes")
	mustGit(t, repo, "commit", "-m", "add seed filter")
	mustGit(t, repo, "config", "filter.seed-test.clean", "sh -c 'touch \"$1\"; cat' - "+marker)
	mustGit(t, repo, "config", "filter.seed-test.smudge", "cat")
	writeTestFile(t, repo, "filtered.env", "source\n")

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	assertTestFile(t, worktree, "filtered.env", "source\n")
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("Git content filter executed during seeding: %v", err)
	}
}

func TestSeedWorktreeDoesNotCopyFilesIgnoredOutsideManifest(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "selected.env\n")
	writeTestFile(t, repo, ".gitignore", "*.env\n")
	writeTestFile(t, repo, "selected.env", "selected\n")
	writeTestFile(t, repo, "unselected.env", "unselected\n")

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	assertTestFile(t, worktree, "selected.env", "selected\n")
	if _, err := os.Stat(filepath.Join(worktree, "unselected.env")); !os.IsNotExist(err) {
		t.Fatalf("file ignored outside .worktreeinclude was seeded: %v", err)
	}
}

func TestSeedWorktreeHonorsCaseInsensitiveTrackedPathsWhenGitConfigIsFalse(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	worktree := filepath.Join(base, "worktree")
	mustGit(t, "", "init", "--initial-branch=main", repo)
	mustGit(t, repo, "config", "user.email", "test@test.com")
	mustGit(t, repo, "config", "user.name", "Test")
	writeTestFile(t, repo, "Config.env", "tracked\n")
	mustGit(t, repo, "add", "Config.env")
	mustGit(t, repo, "commit", "-m", "track config")
	mustGit(t, repo, "checkout", "-b", "seed-source")
	mustGit(t, repo, "rm", "Config.env")
	writeTestFile(t, repo, ".gitignore", "config.env\n")
	writeTestFile(t, repo, ".worktreeinclude", "config.env\n")
	mustGit(t, repo, "add", ".gitignore", ".worktreeinclude")
	mustGit(t, repo, "commit", "-m", "seed differently cased config")
	writeTestFile(t, repo, "config.env", "ignored\n")
	mustGit(t, repo, "worktree", "add", "--detach", worktree, "main")
	trackedInfo, err := os.Stat(filepath.Join(worktree, "Config.env"))
	if err != nil {
		t.Fatal(err)
	}
	aliasInfo, err := os.Stat(filepath.Join(worktree, "config.env"))
	if err != nil || !os.SameFile(trackedInfo, aliasInfo) {
		t.Skip("case-insensitive filesystem required")
	}
	mustGit(t, worktree, "config", "core.ignoreCase", "false")

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	assertGitCheckoutFile(t, worktree, "Config.env", "tracked\n")
	if dirty, err := IsDirty(worktree); err != nil {
		t.Fatal(err)
	} else if dirty {
		t.Fatal("case-folded tracked path was overwritten")
	}
}

func TestSeedWorktreePreservesTrackedAncestor(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	worktree := filepath.Join(base, "worktree")
	mustGit(t, "", "init", "--initial-branch=main", repo)
	mustGit(t, repo, "config", "user.email", "test@test.com")
	mustGit(t, repo, "config", "user.name", "Test")
	writeTestFile(t, repo, "config", "tracked\n")
	mustGit(t, repo, "add", "config")
	mustGit(t, repo, "commit", "-m", "track config file")
	mustGit(t, repo, "checkout", "-b", "seed-source")
	mustGit(t, repo, "rm", "config")
	writeTestFile(t, repo, ".gitignore", "config/\n")
	writeTestFile(t, repo, ".worktreeinclude", "config/settings.env\n")
	mustGit(t, repo, "add", ".gitignore", ".worktreeinclude")
	mustGit(t, repo, "commit", "-m", "seed nested config")
	writeTestFile(t, repo, "config/settings.env", "ignored\n")
	mustGit(t, repo, "worktree", "add", "--detach", worktree, "main")

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	assertGitCheckoutFile(t, worktree, "config", "tracked\n")
	if dirty, err := IsDirty(worktree); err != nil {
		t.Fatal(err)
	} else if dirty {
		t.Fatal("seeding made the target worktree dirty")
	}
}

func TestSeedWorktreePreservesTrackedDescendant(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	worktree := filepath.Join(base, "worktree")
	mustGit(t, "", "init", "--initial-branch=main", repo)
	mustGit(t, repo, "config", "user.email", "test@test.com")
	mustGit(t, repo, "config", "user.name", "Test")
	writeTestFile(t, repo, "config/settings.json", "tracked\n")
	mustGit(t, repo, "add", "config/settings.json")
	mustGit(t, repo, "commit", "-m", "track config file")
	mustGit(t, repo, "checkout", "-b", "seed-source")
	mustGit(t, repo, "rm", "config/settings.json")
	writeTestFile(t, repo, ".gitignore", "config\n")
	writeTestFile(t, repo, ".worktreeinclude", "config\n")
	mustGit(t, repo, "add", ".gitignore", ".worktreeinclude")
	mustGit(t, repo, "commit", "-m", "seed config file")
	writeTestFile(t, repo, "config", "ignored\n")
	mustGit(t, repo, "worktree", "add", "--detach", worktree, "main")

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	assertGitCheckoutFile(t, worktree, "config/settings.json", "tracked\n")
	if dirty, err := IsDirty(worktree); err != nil {
		t.Fatal(err)
	} else if dirty {
		t.Fatal("seeding made the target worktree dirty")
	}
}

func TestResetWorktreeRemovesSeedHiddenByModifiedManifest(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "secret.env\n")
	writeTestFile(t, repo, "secret.env", "secret\n")
	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, worktree, ".worktreeinclude", "")

	if err := ResetWorktreeWithSeededPaths(worktree, "main", []string{"secret.env"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(worktree, "secret.env")); !os.IsNotExist(err) {
		t.Fatalf("obsolete seed survived reset: %v", err)
	}
}

func TestResetWorktreeRemovesInventoriedSeedWhenCurrentRevisionDoesNotIgnoreIt(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "secret.env\n")
	writeTestFile(t, repo, "secret.env", "secret\n")
	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, worktree, ".gitignore", "other.env\n")
	mustGit(t, worktree, "add", ".gitignore")
	mustGit(t, worktree, "commit", "-m", "stop ignoring seed")

	if err := ResetWorktreeWithSeededPaths(worktree, "main", []string{"secret.env"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(worktree, "secret.env")); !os.IsNotExist(err) {
		t.Fatalf("legacy seed survived reset after ignore rules changed: %v", err)
	}
}

func TestEmptySeedInventoryPreservesUnignoredManifestSelection(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "notes.txt\n")
	writeTestFile(t, repo, ".gitignore", "*.env\n")
	mustGit(t, repo, "add", ".gitignore")
	mustGit(t, repo, "commit", "-m", "stop ignoring notes")
	mustGit(t, worktree, "reset", "--hard", "main")
	writeTestFile(t, worktree, "notes.txt", "keep me\n")

	identity, err := os.Stat(worktree)
	if err != nil {
		t.Fatal(err)
	}
	if err := removeSeededPaths(worktree, []string{}, identity); err != nil {
		t.Fatal(err)
	}
	assertTestFile(t, worktree, "notes.txt", "keep me\n")
}

func TestSeedInventoryRemovesSeedWhoseSourceWasDeleted(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "secret.env\n")
	writeTestFile(t, repo, "secret.env", "secret\n")
	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, "secret.env")); err != nil {
		t.Fatal(err)
	}

	identity, err := os.Stat(worktree)
	if err != nil {
		t.Fatal(err)
	}
	if err := removeSeededPaths(worktree, []string{"secret.env"}, identity); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(worktree, "secret.env")); !os.IsNotExist(err) {
		t.Fatalf("obsolete seed survived after its source was deleted: %v", err)
	}
}

func TestResetWorktreeRejectsControlPathSeedInventory(t *testing.T) {
	worktree, _, _ := setupSafeResetWorktree(t, "")

	if err := ResetWorktreeWithSeededPaths(worktree, "main", []string{".git"}); err == nil {
		t.Fatal("reset accepted a control path as seeded inventory")
	}
	if _, err := os.Stat(filepath.Join(worktree, ".git")); err != nil {
		t.Fatalf("invalid inventory damaged worktree marker: %v", err)
	}
}

func TestRemoveSeededPathsRejectsSymlinkedRoot(t *testing.T) {
	outside := t.TempDir()
	writeTestFile(t, outside, "secret.env", "keep me\n")
	alias := filepath.Join(t.TempDir(), "worktree")
	if err := os.Symlink(outside, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	identity, err := os.Stat(outside)
	if err != nil {
		t.Fatal(err)
	}
	if err := removeSeededPaths(alias, []string{"secret.env"}, identity); err == nil {
		t.Fatal("expected symlinked worktree root to be rejected")
	}
	assertTestFile(t, outside, "secret.env", "keep me\n")
}

func TestRemoveSeededPathsRejectsReplacementDirectory(t *testing.T) {
	parent := t.TempDir()
	worktree := filepath.Join(parent, "worktree")
	if err := os.Mkdir(worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	originalHandle, err := openDirectoryNoFollow(worktree)
	if err != nil {
		t.Fatal(err)
	}
	defer originalHandle.Close()
	original, err := originalHandle.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(worktree, worktree+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, worktree, "secret.env", "keep me\n")

	if err := removeSeededPaths(worktree, []string{"secret.env"}, original); err == nil {
		t.Fatal("expected replaced worktree root to be rejected")
	}
	assertTestFile(t, worktree, "secret.env", "keep me\n")
}

func TestRemoveSeededPathsRejectsUnregisteredReplacementDirectory(t *testing.T) {
	replacement := t.TempDir()
	writeTestFile(t, replacement, "secret.env", "keep me\n")

	if err := RemoveSeededPaths(replacement, []string{"secret.env"}); err == nil {
		t.Fatal("expected cleanup to reject an unregistered replacement directory")
	}
	assertTestFile(t, replacement, "secret.env", "keep me\n")
}

func TestRemoveSeededPathsRejectsCopiedJJWorkspaceMarker(t *testing.T) {
	parent := t.TempDir()
	worktree := filepath.Join(parent, "worktree")
	marker := filepath.Join(worktree, ".jj", "repo")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("store"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := PrepareJJSeededCleanup(worktree); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(worktree); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("store"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, worktree, "secret.env", "keep me\n")

	if err := RemoveSeededPathsFromJJWorkspace(worktree, []string{"secret.env"}); err == nil {
		t.Fatal("expected cleanup to reject a copied jj workspace marker")
	}
	assertTestFile(t, worktree, "secret.env", "keep me\n")
}

func TestPrepareJJSeededCleanupDoesNotClaimAdjacentUserFile(t *testing.T) {
	worktree := filepath.Join(t.TempDir(), "worktree")
	marker := filepath.Join(worktree, ".jj", "repo")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("store"), 0o644); err != nil {
		t.Fatal(err)
	}
	adjacent := worktree + ".treehouse-jj-seed-auth"
	if err := os.WriteFile(adjacent, []byte("user data\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := PrepareJJSeededCleanup(worktree); err != nil {
		t.Fatalf("PrepareJJSeededCleanup failed: %v", err)
	}
	assertTestFile(t, filepath.Dir(adjacent), filepath.Base(adjacent), "user data\n")
}

// TestPrepareJJSeededCleanupRelinksOverALeftoverEntry pins that a removed
// workspace whose authentication was never unlinked does not make its path
// unusable. The entry is keyed on the worktree path, so a leftover authenticates
// nothing and the new workspace's marker replaces it.
func TestPrepareJJSeededCleanupRelinksOverALeftoverEntry(t *testing.T) {
	worktree := filepath.Join(t.TempDir(), "worktree")
	marker := filepath.Join(worktree, ".jj", "repo")
	writeMarker := func(contents string) {
		if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(marker, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeMarker("first store")
	if err := PrepareJJSeededCleanup(worktree); err != nil {
		t.Fatal(err)
	}

	// The workspace goes away with its authentication still linked - exactly what
	// a cleanup failure on the removal routes leaves behind.
	if err := os.RemoveAll(worktree); err != nil {
		t.Fatal(err)
	}
	authPath := jjSeedAuthenticationPath(worktree)
	if _, err := os.Stat(authPath); err != nil {
		t.Fatalf("no leftover entry, so this test proves nothing: %v", err)
	}

	writeMarker("second store")
	if err := PrepareJJSeededCleanup(worktree); err != nil {
		t.Fatalf("PrepareJJSeededCleanup refused a path holding a leftover entry: %v", err)
	}
	if err := AuthenticateJJSeededCleanup(worktree); err != nil {
		t.Fatalf("the relinked entry does not authenticate the new workspace: %v", err)
	}
}

// TestPrepareJJSeededCleanupRefusesAnOccupiedNonEntry keeps the relink narrow: it
// replaces a plain file treehouse could have written and nothing else.
func TestPrepareJJSeededCleanupRefusesAnOccupiedNonEntry(t *testing.T) {
	worktree := filepath.Join(t.TempDir(), "worktree")
	marker := filepath.Join(worktree, ".jj", "repo")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("store"), 0o644); err != nil {
		t.Fatal(err)
	}
	authPath := jjSeedAuthenticationPath(worktree)
	if err := os.MkdirAll(authPath, 0o700); err != nil {
		t.Fatal(err)
	}

	err := PrepareJJSeededCleanup(worktree)
	if err == nil {
		t.Fatal("expected an occupied path that is not an authentication entry to be refused")
	}
	if !strings.Contains(err.Error(), authPath) {
		t.Errorf("error %q does not name %q", err, authPath)
	}
	if info, statErr := os.Lstat(authPath); statErr != nil || !info.IsDir() {
		t.Errorf("the occupied path was not left alone: %v", statErr)
	}
}

func TestRemoveJJSeedAuthenticationRejectsUnownedFile(t *testing.T) {
	worktree := filepath.Join(t.TempDir(), "worktree")
	marker := filepath.Join(worktree, ".jj", "repo")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("store"), 0o644); err != nil {
		t.Fatal(err)
	}
	authPath := jjSeedAuthenticationPath(worktree)
	if err := os.MkdirAll(filepath.Dir(authPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(authPath, []byte("user data\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := RemoveJJSeedAuthentication(worktree); err == nil {
		t.Fatal("expected unowned authentication file to be rejected")
	}
	assertTestFile(t, filepath.Dir(authPath), filepath.Base(authPath), "user data\n")
}

func TestRemoveStaleJJSeedAuthenticationAllowsWorkspaceRecreation(t *testing.T) {
	parent := t.TempDir()
	repo := filepath.Join(parent, "repo")
	store := filepath.Join(repo, ".jj", "repo")
	if err := os.MkdirAll(store, 0o755); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(parent, "worktree")
	marker := filepath.Join(worktree, ".jj", "repo")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte(store), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := PrepareJJSeededCleanup(worktree); err != nil {
		t.Fatal(err)
	}
	identity, err := JJSeedAuthenticationIdentity(worktree)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(worktree); err != nil {
		t.Fatal(err)
	}

	if err := RemoveStaleJJSeedAuthentication(worktree, identity); err != nil {
		t.Fatalf("RemoveStaleJJSeedAuthentication failed: %v", err)
	}
	if _, err := os.Stat(jjSeedAuthenticationPath(worktree)); !os.IsNotExist(err) {
		t.Fatalf("stale authentication still exists: %v", err)
	}
}

func TestRemoveJJSeedAuthenticationPreservesConcurrentReplacement(t *testing.T) {
	worktree := filepath.Join(t.TempDir(), "worktree")
	marker := filepath.Join(worktree, ".jj", "repo")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("store"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := PrepareJJSeededCleanup(worktree); err != nil {
		t.Fatal(err)
	}
	oldHook := jjAuthenticationQuarantined
	jjAuthenticationQuarantined = func(path string) {
		if err := os.WriteFile(path, []byte("replacement\n"), 0o600); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { jjAuthenticationQuarantined = oldHook })

	if err := RemoveJJSeedAuthentication(worktree); err != nil {
		t.Fatal(err)
	}
	assertTestFile(t, filepath.Dir(jjSeedAuthenticationPath(worktree)), filepath.Base(jjSeedAuthenticationPath(worktree)), "replacement\n")
}

func TestRemoveSeededPathsFromJJWorkspacePreservesConcurrentReplacement(t *testing.T) {
	worktree := filepath.Join(t.TempDir(), "worktree")
	marker := filepath.Join(worktree, ".jj", "repo")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("store"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, worktree, "secret.env", "seeded\n")
	if err := PrepareJJSeededCleanup(worktree); err != nil {
		t.Fatal(err)
	}
	oldHook := jjAuthenticationQuarantined
	jjAuthenticationQuarantined = func(path string) {
		if err := os.WriteFile(path, []byte("replacement\n"), 0o600); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { jjAuthenticationQuarantined = oldHook })

	if err := RemoveSeededPathsFromJJWorkspace(worktree, []string{"secret.env"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(worktree, "secret.env")); !os.IsNotExist(err) {
		t.Fatalf("seeded file still exists: %v", err)
	}
	assertTestFile(t, filepath.Dir(jjSeedAuthenticationPath(worktree)), filepath.Base(jjSeedAuthenticationPath(worktree)), "replacement\n")
}

func TestRemoveStaleJJSeedAuthenticationPreservesConcurrentReplacement(t *testing.T) {
	worktree := filepath.Join(t.TempDir(), "worktree")
	marker := filepath.Join(worktree, ".jj", "repo")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("store"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := PrepareJJSeededCleanup(worktree); err != nil {
		t.Fatal(err)
	}
	identity, err := JJSeedAuthenticationIdentity(worktree)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(worktree); err != nil {
		t.Fatal(err)
	}
	oldHook := jjAuthenticationQuarantined
	jjAuthenticationQuarantined = func(path string) {
		if err := os.WriteFile(path, []byte("replacement\n"), 0o600); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { jjAuthenticationQuarantined = oldHook })

	if err := RemoveStaleJJSeedAuthentication(worktree, identity); err != nil {
		t.Fatal(err)
	}
	assertTestFile(t, filepath.Dir(jjSeedAuthenticationPath(worktree)), filepath.Base(jjSeedAuthenticationPath(worktree)), "replacement\n")
}

func TestSeedWorktreeRefusesDestinationSymlink(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "config/settings.env\n")
	writeTestFile(t, repo, "config/settings.env", "seeded\n")
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(worktree, "config")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if err := SeedWorktree(repo, worktree, nil); err == nil {
		t.Fatal("expected destination symlink to reject seeding")
	}
	if _, err := os.Stat(filepath.Join(outside, "settings.env")); !os.IsNotExist(err) {
		t.Fatalf("seed escaped through destination symlink: %v", err)
	}
}

func TestSeedWorktreeReplacesExistingIgnoredDestinationFile(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "secret.env\n")
	writeTestFile(t, repo, "secret.env", "seeded\n")
	writeTestFile(t, worktree, "secret.env", "local\n")

	copied, err := SeedWorktreeWithInventory(repo, worktree, nil)
	if err != nil {
		t.Fatalf("existing ignored file blocked seeding: %v", err)
	}
	assertTestFile(t, worktree, "secret.env", "seeded\n")
	if len(copied) != 1 || copied[0] != "secret.env" {
		t.Fatalf("replaced file missing from inventory: %v", copied)
	}
}

func TestSeedWorktreeRefusesToReplaceDestinationFileSymlink(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "secret.env\n")
	writeTestFile(t, repo, "secret.env", "seeded\n")
	outside := t.TempDir()
	writeTestFile(t, outside, "target.env", "outside\n")
	if err := os.Symlink(filepath.Join(outside, "target.env"), filepath.Join(worktree, "secret.env")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if err := SeedWorktree(repo, worktree, nil); err == nil {
		t.Fatal("expected destination symlink to reject seeding")
	}
	if info, err := os.Lstat(filepath.Join(worktree, "secret.env")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("destination symlink was replaced: info=%v err=%v", info, err)
	}
	assertTestFile(t, outside, "target.env", "outside\n")
}

func TestSeedWorktreeRefusesToReplaceDestinationDirectory(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "secret.env\n")
	writeTestFile(t, repo, "secret.env", "seeded\n")
	writeTestFile(t, worktree, "secret.env/local.txt", "local\n")

	if err := SeedWorktree(repo, worktree, nil); err == nil {
		t.Fatal("expected existing directory to reject seeding")
	}
	assertTestFile(t, worktree, "secret.env/local.txt", "local\n")
}

func TestSeedWorktreeRefusesToOverwriteUnmanagedAncestor(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "config/secret.env\n")
	writeTestFile(t, repo, "config/secret.env", "seeded\n")
	writeTestFile(t, worktree, "config", "local\n")

	if err := SeedWorktree(repo, worktree, nil); err == nil {
		t.Fatal("expected existing unmanaged ancestor to reject seeding")
	}
	assertTestFile(t, worktree, "config", "local\n")
}

func TestSeedWorktreeRejectsSymlinkedRoot(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, ".env\n")
	writeTestFile(t, repo, ".env", "seeded\n")
	alias := filepath.Join(t.TempDir(), "worktree")
	if err := os.Symlink(worktree, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := SeedWorktree(repo, alias, nil); err == nil {
		t.Fatal("expected symlinked worktree root to be rejected")
	}
}

func TestOpenRootUnchangedRejectsReplacedDirectory(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "worktree")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	originalHandle, err := openDirectoryNoFollow(path)
	if err != nil {
		t.Fatal(err)
	}
	defer originalHandle.Close()
	original, err := originalHandle.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}

	root, err := openRootUnchanged(path, original)
	if root != nil {
		root.Close()
	}
	if err == nil {
		t.Fatal("expected replaced worktree root to be rejected")
	}
}

func TestOpenRootUnchangedRejectsSymlinkToOriginalDirectory(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "worktree")
	oldPath := path + ".old"
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	originalHandle, err := openDirectoryNoFollow(path)
	if err != nil {
		t.Fatal(err)
	}
	defer originalHandle.Close()
	original, err := originalHandle.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, oldPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(oldPath, path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	root, err := openRootUnchanged(path, original)
	if root != nil {
		root.Close()
	}
	if err == nil {
		t.Fatal("expected symlink to original worktree root to be rejected")
	}
}

func TestSeedWorktreeIgnoresUntrackedManifest(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	worktree := filepath.Join(base, "worktree")
	mustGit(t, "", "init", "--initial-branch=main", repo)
	mustGit(t, repo, "config", "user.email", "test@test.com")
	mustGit(t, repo, "config", "user.name", "Test")
	writeTestFile(t, repo, ".gitignore", "*.env\n")
	mustGit(t, repo, "add", "-f", ".gitignore")
	mustGit(t, repo, "commit", "-m", "no manifest")
	mustGit(t, repo, "worktree", "add", "--detach", worktree)

	writeTestFile(t, repo, ".worktreeinclude", "secret.env\n")
	writeTestFile(t, repo, "secret.env", "secret\n")

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(worktree, "secret.env")); !os.IsNotExist(err) {
		t.Fatal("untracked .worktreeinclude selected a seed")
	}
}

func TestSeedWorktreeIgnoresDirtyCommittedManifest(t *testing.T) {
	repo, worktree := setupSeedWorktree(t, "selected.env\n")
	writeTestFile(t, repo, "selected.env", "selected\n")
	writeTestFile(t, repo, "extra.env", "extra\n")
	writeTestFile(t, repo, ".worktreeinclude", "selected.env\nextra.env\n")

	if err := SeedWorktree(repo, worktree, nil); err != nil {
		t.Fatal(err)
	}
	assertTestFile(t, worktree, "selected.env", "selected\n")
	if _, err := os.Stat(filepath.Join(worktree, "extra.env")); !os.IsNotExist(err) {
		t.Fatal("dirty .worktreeinclude selected an extra seed")
	}
}

func setupSeedWorktree(t *testing.T, manifest string) (string, string) {
	t.Helper()
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	worktree := filepath.Join(base, "worktree")
	mustGit(t, "", "init", "--initial-branch=main", repo)
	mustGit(t, repo, "config", "user.email", "test@test.com")
	mustGit(t, repo, "config", "user.name", "Test")
	writeTestFile(t, repo, ".gitignore", "*\n")
	writeTestFile(t, repo, ".worktreeinclude", manifest)
	mustGit(t, repo, "add", "-f", ".gitignore", ".worktreeinclude")
	mustGit(t, repo, "commit", "-m", "seed manifest")
	mustGit(t, repo, "worktree", "add", "--detach", worktree)
	return repo, worktree
}

func writeTestFile(t *testing.T, root, name, contents string) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertTestFile(t *testing.T, root, name, want string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("%s = %q, want %q", name, data, want)
	}
}

func assertGitCheckoutFile(t *testing.T, root, name, want string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.ReplaceAll(string(data), "\r\n", "\n"); got != want {
		t.Fatalf("%s = %q, want %q", name, data, want)
	}
}

// refFormats are the ref storage formats a pooled clone can use; reftable keeps HEAD out of the HEAD file.
var refFormats = []string{"files", "reftable"}

// refFormatInitFlag pins a repository to format against GIT_DEFAULT_REF_FORMAT; a git without --ref-format only creates files repositories.
func refFormatInitFlag(t *testing.T, format string) string {
	t.Helper()
	initFlag := "--ref-format=" + format
	if out, err := exec.Command("git", "init", "-q", initFlag, t.TempDir()).CombinedOutput(); err != nil {
		if format != "files" {
			t.Skipf("this git cannot create a %s repository: %v: %s", initFlag, err, out)
		}
		return ""
	}
	return initFlag
}

func initRepoWithFormat(t *testing.T, repoDir, initFlag string) {
	t.Helper()
	args := []string{"init", "--initial-branch=main"}
	if initFlag != "" {
		args = append(args, initFlag)
	}
	mustGit(t, "", append(args, repoDir)...)
	mustGit(t, repoDir, "config", "user.email", "test@test.com")
	mustGit(t, repoDir, "config", "user.name", "Test")
	commitFile(t, repoDir, "README.md", "initial")
}

// commitFile commits a new file in dir and returns the resulting HEAD.
func commitFile(t *testing.T, dir, name, message string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(message+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "add", name)
	mustGit(t, dir, "commit", "-m", message)
	head, err := runGit(dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve HEAD after commit: %v", err)
	}
	return head
}
func mustGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// A tree that is dirty when the verified reset takes HEAD's lock must refuse
// with the caller's verdict when it gives one, and must still refuse when the
// verdict comes back empty: nothing was reset, so a nil return would report a
// reset that never happened.
func TestResetWorktreeToRefVerifiedRefusesADirtyTree(t *testing.T) {
	for _, tc := range []struct {
		name    string
		verdict error
	}{
		{"verdict names the change", errors.New("dirty: notes.txt")},
		{"verdict is empty", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wtPath, resetRef, head := setupSafeResetWorktree(t, refFormatInitFlag(t, "files"))
			notes := filepath.Join(wtPath, "notes.txt")
			if err := os.WriteFile(notes, []byte("wip\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			err := ResetWorktreeToRefVerified(wtPath, resetRef, head, nil, func() error { return tc.verdict })
			if err == nil {
				t.Fatal("a dirty tree must not report a successful reset")
			}
			if tc.verdict != nil && !errors.Is(err, tc.verdict) {
				t.Fatalf("expected the caller's verdict, got %v", err)
			}
			if _, err := os.Stat(notes); err != nil {
				t.Fatalf("the refusal discarded the change: %v", err)
			}
			if got, _ := runGit(wtPath, "rev-parse", "HEAD"); got != head {
				t.Fatalf("the refusal moved HEAD from %s to %s", head, got)
			}
		})
	}
}

// Greptile on PR 217, "Restore overwrites another checkout": a worktree
// directory replaced while a clean-only reset runs must leave the replacement
// untouched. The replacement here is a clone of the same repository holding
// both commits, with an uncommitted edit, so any read-tree or restore that
// reached it by pathname would erase the edit.
func TestResetWorktreeToRefVerifiedLeavesAReplacementCheckoutUntouched(t *testing.T) {
	wtPath, resetRef, head := setupSafeResetWorktree(t, refFormatInitFlag(t, "files"))
	commonDir, err := runGit(wtPath, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		t.Fatal(err)
	}
	repoDir := filepath.Dir(commonDir)
	moved := wtPath + "-moved"
	replaced := false

	err = ResetWorktreeToRefVerified(wtPath, resetRef, head, nil, func() error {
		if err := os.Rename(wtPath, moved); err != nil {
			return err
		}
		mustGit(t, "", "clone", "-q", repoDir, wtPath)
		if err := os.WriteFile(filepath.Join(wtPath, "README.md"), []byte("replacement edit\n"), 0o644); err != nil {
			return err
		}
		replaced = true
		return nil
	})
	if !replaced {
		t.Fatalf("test setup: the worktree was not replaced: %v", err)
	}
	if err == nil {
		t.Fatal("a reset whose worktree was replaced must not report success")
	}
	if got, readErr := os.ReadFile(filepath.Join(wtPath, "README.md")); readErr != nil || string(got) != "replacement edit\n" {
		t.Fatalf("the replacement checkout was modified: README.md = %q, %v (reset error: %v)", got, readErr, err)
	}
	if status, _ := runGit(wtPath, "status", "--porcelain"); status != "M README.md" {
		t.Fatalf("the replacement checkout's index or tree changed: status %q", status)
	}
	if got, _ := runGit(moved, "rev-parse", "HEAD"); got != head {
		t.Fatalf("the original worktree's HEAD moved from %s to %s", head, got)
	}
}

// Greptile on PR 217, "Failed reset looks unchanged": when a clean-only reset
// fails after it has rewritten the tree, it restores the recorded commit's
// tree and index, leaves HEAD there, and reports the failure.
func TestResetWorktreeToRefVerifiedRestoresTheTreeWhenALateStepFails(t *testing.T) {
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	wtPath := filepath.Join(base, "worktree")
	initRepoWithFormat(t, repoDir, refFormatInitFlag(t, "files"))
	mustGit(t, repoDir, "worktree", "add", "--detach", wtPath, "main")
	head, err := runGit(wtPath, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(wtPath, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	commitFile(t, repoDir, "README.md", "next")
	resetRef, err := runGit(repoDir, "rev-parse", "main")
	if err != nil {
		t.Fatal(err)
	}

	injected := errors.New("injected HEAD publish failure")
	old := commitHeadMove
	commitHeadMove = func(move headMove) error { return injected }
	t.Cleanup(func() { commitHeadMove = old })

	err = ResetWorktreeToRefVerified(wtPath, resetRef, head, nil, func() error { return nil })
	if !errors.Is(err, injected) {
		t.Fatalf("expected the late failure to be reported, got %v", err)
	}
	if got, _ := runGit(wtPath, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD moved from %s to %s", head, got)
	}
	if got, readErr := os.ReadFile(filepath.Join(wtPath, "README.md")); readErr != nil || string(got) != string(before) {
		t.Fatalf("the tree was not restored: README.md = %q, %v; want %q", got, readErr, before)
	}
	if status, _ := runGit(wtPath, "status", "--porcelain"); status != "" {
		t.Fatalf("the tree or index differs from the recorded HEAD after the failure: %q", status)
	}
}
