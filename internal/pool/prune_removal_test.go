package pool

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// sealedSlot returns a returned (idle, clean) slot whose git-ignored sealed/r1
// directory is read-only, next to a plain clean slot, as in issue #214.
func sealedSlot(t *testing.T) (repoDir, poolDir, sealed, clean string) {
	t.Helper()
	skipWithoutPOSIXPermissions(t)
	repoDir, poolDir = setupRepo(t)
	if err := os.WriteFile(filepath.Join(repoDir, ".gitignore"), []byte("sealed/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repoDir, "add", ".gitignore")
	runGit(t, repoDir, "commit", "-m", "Ignore sealed output")
	runGit(t, repoDir, "push", "origin", "main")
	var err error
	if sealed, err = Acquire(repoDir, poolDir, 4, nil); err != nil {
		t.Fatal(err)
	}
	if clean, err = Acquire(repoDir, poolDir, 4, nil); err != nil {
		t.Fatal(err)
	}
	for _, slot := range []string{sealed, clean} {
		if err := Release(poolDir, slot); err != nil {
			t.Fatal(err)
		}
	}
	sealDir(t, filepath.Join(sealed, "sealed", "r1"))
	return repoDir, poolDir, sealed, clean
}

func slotEntry(t *testing.T, poolDir, path string) WorktreeEntry {
	t.Helper()
	state, err := ReadState(poolDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range state.Worktrees {
		if entry.Path == path {
			return entry
		}
	}
	t.Fatalf("slot %s missing from state", path)
	return WorktreeEntry{}
}

func TestPruneSkipsSlotWithReadOnlyDirectoryBeforeDeregistering(t *testing.T) {
	repoDir, poolDir, sealed, clean := sealedSlot(t)
	admin := strings.TrimSpace(gitOut(t, sealed, "rev-parse", "--absolute-git-dir"))
	marker, err := os.ReadFile(filepath.Join(sealed, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	before := slotEntry(t, poolDir, sealed)
	file := filepath.Join(sealed, "sealed", "r1", "f")
	rel := filepath.Join("sealed", "r1")

	for _, dryRun := range []bool{true, false} {
		result, err := Prune(repoDir, poolDir, dryRun, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Skipped) != 1 || result.Skipped[0].Path != sealed ||
			result.Skipped[0].Category != pruneSkipRemovalBlocked ||
			result.Skipped[0].Reason != "read-only directory: "+rel {
			t.Fatalf("dryRun=%v: expected a removal-blocked skip naming %s, got %#v", dryRun, rel, result.Skipped)
		}
		if dryRun {
			if len(result.Candidates) != 1 || result.Candidates[0].Path != clean {
				t.Fatalf("dry run must predict only the clean sibling, got %#v", result.Candidates)
			}
		} else if len(result.Pruned) != 1 || result.Pruned[0].Path != clean {
			t.Fatalf("expected only the clean sibling pruned, got %#v", result.Pruned)
		}

		// Nothing was deregistered or deleted for the blocked slot.
		if _, err := os.Stat(admin); err != nil {
			t.Fatalf("dryRun=%v: git registration lost: %v", dryRun, err)
		}
		if got, err := os.ReadFile(filepath.Join(sealed, ".git")); err != nil || string(got) != string(marker) {
			t.Fatalf("dryRun=%v: .git marker changed: %q, %v", dryRun, got, err)
		}
		if data, err := os.ReadFile(file); err != nil || string(data) != "sealed\n" {
			t.Fatalf("dryRun=%v: sealed file changed: %q, %v", dryRun, data, err)
		}
		if !reflect.DeepEqual(slotEntry(t, poolDir, sealed), before) {
			t.Fatalf("dryRun=%v: state entry changed", dryRun)
		}
		runGit(t, sealed, "status", "--porcelain")
	}

	// Once the directory is writable again the slot is an ordinary candidate.
	if err := os.Chmod(filepath.Join(sealed, "sealed", "r1"), 0o700); err != nil {
		t.Fatal(err)
	}
	result, err := Prune(repoDir, poolDir, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pruned) != 1 || result.Pruned[0].Path != sealed || len(result.Skipped) != 0 {
		t.Fatalf("expected the unsealed slot pruned, got %#v", result)
	}
}

func TestPruneDoesNotFollowSymlinkToReadOnlyDirectory(t *testing.T) {
	skipWithoutPOSIXPermissions(t)
	repoDir, poolDir := setupRepo(t)
	if err := os.WriteFile(filepath.Join(repoDir, ".gitignore"), []byte("link\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repoDir, "add", ".gitignore")
	runGit(t, repoDir, "commit", "-m", "Ignore link")
	runGit(t, repoDir, "push", "origin", "main")
	slot, err := Acquire(repoDir, poolDir, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Release(poolDir, slot); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	sealDir(t, filepath.Join(outside, "sealed"))
	if err := os.Symlink(outside, filepath.Join(slot, "link")); err != nil {
		t.Fatal(err)
	}

	result, err := Prune(repoDir, poolDir, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candidates) != 1 || result.Candidates[0].Path != slot || len(result.Skipped) != 0 {
		t.Fatalf("a symlink to a sealed directory must not block the slot, got %#v", result)
	}
}

func TestPruneSkipsOrphanWithReadOnlyDirectory(t *testing.T) {
	skipWithoutPOSIXPermissions(t)
	repoDir, poolDir := setupRepo(t)
	wtPath, err := Acquire(repoDir, poolDir, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Release(poolDir, wtPath); err != nil {
		t.Fatal(err)
	}
	sealDir(t, filepath.Join(wtPath, "sealed", "r1"))
	marker := filepath.Join(wtPath, ".git")
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	gitDir := strings.TrimSpace(strings.TrimPrefix(string(data), "gitdir: "))
	relative, err := filepath.Rel(wtPath, gitDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("gitdir: "+relative+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(repoDir); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(wtPath, "sealed", "r1", "f")
	before := slotEntry(t, poolDir, wtPath)

	for _, dryRun := range []bool{true, false} {
		result, err := PrunePoolWithOptions(poolDir, PruneOptions{DryRun: dryRun, PruneOrphans: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Candidates) != 0 || len(result.Pruned) != 0 || len(result.Skipped) != 1 ||
			result.Skipped[0].Category != pruneSkipRemovalBlocked ||
			result.Skipped[0].Reason != "read-only directory: "+filepath.Join("sealed", "r1") {
			t.Fatalf("dryRun=%v: expected a removal-blocked orphan skip, got %#v", dryRun, result)
		}
		if _, err := os.Stat(file); err != nil {
			t.Fatalf("dryRun=%v: orphan content was deleted: %v", dryRun, err)
		}
		if !reflect.DeepEqual(slotEntry(t, poolDir, wtPath), before) {
			t.Fatalf("dryRun=%v: state entry changed", dryRun)
		}
	}
}
