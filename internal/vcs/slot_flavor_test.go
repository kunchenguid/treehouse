package vcs

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSlotFlavorForEveryMarkerCombination runs every pairing of .git and .jj
// states a slot can hold, under every opt-in. An existing slot keeps the flavor
// it was created with: a .jj/repo pointer file is a jj workspace whether or not
// jj colocated it, the opt-in never changes the answer, and a .git registration
// that is not this slot's is refused.
func TestSlotFlavorForEveryMarkerCombination(t *testing.T) {
	isolateUserConfig(t)
	write := func(t *testing.T, path, contents string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkdir := func(t *testing.T, path string) {
		t.Helper()
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	register := func(t *testing.T, slot, backlink string) {
		gitdir := filepath.Join(filepath.Dir(slot), "main", ".git", "worktrees", "slot")
		write(t, filepath.Join(gitdir, "gitdir"), backlink+"\n")
		write(t, filepath.Join(slot, ".git"), "gitdir: "+gitdir+"\n")
	}

	gitStates := map[string]func(t *testing.T, slot string){
		"absent":     func(*testing.T, string) {},
		"repository": func(t *testing.T, slot string) { mkdir(t, filepath.Join(slot, ".git")) },
		"registered": func(t *testing.T, slot string) { register(t, slot, filepath.Join(slot, ".git")) },
		"foreign": func(t *testing.T, slot string) {
			other := filepath.Join(filepath.Dir(slot), "other")
			mkdir(t, other)
			register(t, slot, filepath.Join(other, ".git"))
		},
	}
	jjStates := map[string]func(t *testing.T, slot string){
		"absent": func(*testing.T, string) {},
		"file":   func(t *testing.T, slot string) { write(t, filepath.Join(slot, ".jj"), "") },
		"empty":  func(t *testing.T, slot string) { mkdir(t, filepath.Join(slot, ".jj")) },
		"store":  func(t *testing.T, slot string) { mkdir(t, filepath.Join(slot, ".jj", "repo")) },
		"pointer": func(t *testing.T, slot string) {
			store := filepath.Join(filepath.Dir(slot), "main", ".jj", "repo")
			mkdir(t, store)
			write(t, filepath.Join(slot, ".jj", "repo"), store)
		},
	}
	want := map[string]map[string]string{
		"absent":     {"absent": "", "file": "", "empty": "jj", "store": "jj", "pointer": "jj"},
		"repository": {"absent": "git", "file": "git", "empty": "git", "store": "git", "pointer": "jj"},
		"registered": {"absent": "git", "file": "git", "empty": "git", "store": "git", "pointer": "jj"},
		"foreign":    {"absent": "error", "file": "error", "empty": "error", "store": "error", "pointer": "error"},
	}

	for gitState, makeGit := range gitStates {
		for jjState, makeJJ := range jjStates {
			for _, optIn := range []string{"", "git", "jj"} {
				t.Run("git "+gitState+"/jj "+jjState+"/opt-in "+optIn, func(t *testing.T) {
					t.Setenv("TREEHOUSE_VCS", optIn)
					slot := filepath.Join(t.TempDir(), "slot")
					mkdir(t, slot)
					makeGit(t, slot)
					makeJJ(t, slot)

					got, err := WorktreeBackendNameChecked(slot)
					if err != nil {
						got = "error"
					}
					if got != want[gitState][jjState] {
						t.Fatalf("slot flavor = %q (err %v), want %q", got, err, want[gitState][jjState])
					}

					// Return resets through this dispatch and removal through the next.
					backend, err := destructiveBackendForWorktree(slot)
					if got == "" || got == "error" {
						if err == nil {
							t.Fatalf("a slot of flavor %q must not be reset, got backend %s", got, backend.Name())
						}
						return
					}
					if err != nil || backend.Name() != got {
						t.Fatalf("reset dispatch = %v (err %v), want %s", backend, err, got)
					}
					if name := backendForRemoval(slot, slot).Name(); name != got {
						t.Fatalf("removal dispatch = %s, want %s", name, got)
					}
				})
			}
		}
	}
}

// A colocated secondary workspace inherits the main root's opt-in like a
// .jj-only one, so commands run from inside it select the same backend.
func TestBackendForColocatedWorkspaceInheritsMainRootOptIn(t *testing.T) {
	isolateUserConfig(t)
	main := fakeJJOnlyRepo(t)
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".jj"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, contents := range map[string]string{
		filepath.Join(ws, ".jj", "repo"): filepath.Join(main, ".jj", "repo"),
		filepath.Join(ws, ".git"):        "gitdir: elsewhere\n",
	} {
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if got := backendFor(ws).Name(); got != "git" {
		t.Fatalf("without an opt-in: got %q, want git", got)
	}
	writeVCSKey(t, filepath.Join(main, "treehouse.toml"), "jj")
	if got := backendFor(ws).Name(); got != "jj" {
		t.Fatalf("with the main root opted in: got %q, want jj", got)
	}
}
