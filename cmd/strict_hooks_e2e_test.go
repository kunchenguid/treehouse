package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGetStrictHooks(t *testing.T) {
	for _, lease := range []bool{false, true} {
		for _, reuse := range []bool{false, true} {
			t.Run(fmt.Sprintf("lease=%t/reuse=%t", lease, reuse), func(t *testing.T) {
				repoDir, homeDir := setupTestRepo(t)
				shellEnv := []string{"SHELL=" + exitShellBin, "COMSPEC=" + exitShellBin}
				var previous string
				if reuse {
					stdout, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "get", "--lease")
					if code != 0 {
						t.Fatalf("initial get failed: %s", stderr)
					}
					previous = strings.TrimSpace(stdout)
					if _, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "return", previous); code != 0 {
						t.Fatalf("return failed: %s", stderr)
					}
				}

				args := []string{"get"}
				var env []string
				if lease {
					args = append(args, "--lease")
				} else {
					// On Windows the hook runner reads COMSPEC too, so the
					// interactive case cannot swap it for the exit shell.
					// A failing get never reaches the shell.
					env = shellEnv[:1]
				}
				writeUserConfig(t, homeDir, "[hooks]\nfail_on_error = true\npost_create = [\"echo partial > setup-partial.txt && exit 42\", \"echo ok > second-ran.txt\"]\n")
				stdout, stderr, code := runTreehouse(t, repoDir, homeDir, env, args...)
				if code != ExitFailure || stdout != "" {
					t.Fatalf("failed hook granted acquisition: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
				}
				for _, want := range []string{"post_create", "setup-partial.txt && exit 42", "exit 42", "treehouse return"} {
					if !strings.Contains(stderr, want) {
						t.Errorf("stderr missing %q: %s", want, stderr)
					}
				}
				if strings.Contains(stderr, "Entered worktree") || strings.Contains(stderr, "Leased worktree") {
					t.Fatalf("failed hook still announced the slot: %s", stderr)
				}

				status, _, code := runTreehouse(t, repoDir, homeDir, nil, "status", "--json")
				if code != 0 || !strings.Contains(status, "quarantined:") || strings.Contains(status, `"lease_id":""`) {
					t.Fatalf("failed slot not quarantined: exit=%d %s", code, status)
				}

				// The next get works, on a different slot.
				writeUserConfig(t, homeDir, "[hooks]\nfail_on_error = true\npost_create = [\"echo ready\"]\n")
				stdout, stderr, code = runTreehouse(t, repoDir, homeDir, nil, "get", "--lease")
				if code != 0 || !strings.Contains(stderr, "ready") {
					t.Fatalf("later get failed: exit=%d stderr=%s", code, stderr)
				}
				next := strings.TrimSpace(stdout)
				failed := failedSlot(t, repoDir, homeDir)
				if next == failed {
					t.Fatalf("failed slot %s was handed out again", failed)
				}
				if reuse && failed != previous {
					t.Fatalf("expected the reused slot %s to fail, got %s", previous, failed)
				}
				// Nothing the hooks wrote is deleted, and setup stopped at the failure.
				if _, err := os.Stat(filepath.Join(failed, "setup-partial.txt")); err != nil {
					t.Fatalf("setup output was lost: %v", err)
				}
				if _, err := os.Stat(filepath.Join(failed, "second-ran.txt")); !os.IsNotExist(err) {
					t.Fatalf("setup continued after the failure: %v", err)
				}
			})
		}
	}
}

func TestGetStrictHooksPassingHookGrantsSlot(t *testing.T) {
	repoDir, homeDir := setupTestRepo(t)
	writeUserConfig(t, homeDir, "[hooks]\nfail_on_error = true\npost_create = [\"echo ready\"]\n")
	stdout, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "get", "--lease", "--json", "--lease-holder", "worker")
	if code != 0 || !strings.Contains(stdout, `"lease_id"`) || !strings.Contains(stdout, `"worker"`) {
		t.Fatalf("passing hook did not grant the lease: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
	}
	status, _, _ := runTreehouse(t, repoDir, homeDir, nil, "status", "--json")
	if strings.Contains(status, "quarantined:") || !strings.Contains(status, `"worker"`) {
		t.Fatalf("granted slot reads wrong: %s", status)
	}
}

func TestGetFailingHookWithoutStrictModeStillSucceeds(t *testing.T) {
	repoDir, homeDir := setupTestRepo(t)
	writeUserConfig(t, homeDir, "[hooks]\npost_create = [\"exit 42\"]\n")
	// A repository file must not be able to turn strict mode on.
	if err := os.WriteFile(filepath.Join(repoDir, "treehouse.toml"), []byte("[hooks]\nfail_on_error = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "get", "--lease")
	if code != 0 || strings.TrimSpace(stdout) == "" || !strings.Contains(stderr, "hook command failed") {
		t.Fatalf("default behaviour changed: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "ignoring [hooks]") || !strings.Contains(stderr, "fail_on_error") {
		t.Fatalf("ignored repo key not named: %s", stderr)
	}
}

func failedSlot(t *testing.T, repoDir, homeDir string) string {
	t.Helper()
	stdout, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "status", "--json")
	var statuses []struct {
		Path        string `json:"path"`
		LeaseHolder string `json:"lease_holder"`
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &statuses) != nil {
		t.Fatalf("status failed: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
	}
	for _, s := range statuses {
		if strings.HasPrefix(s.LeaseHolder, "quarantined:") {
			return s.Path
		}
	}
	t.Fatalf("no quarantined slot: %s", stdout)
	return ""
}

func TestGetStrictHooksTakenOverSlotGetsNoReturnAdvice(t *testing.T) {
	repoDir, homeDir := setupTestRepo(t)
	// The hook gives its own slot away and then fails.
	writeUserConfig(t, homeDir, "[hooks]\nfail_on_error = true\npost_create = ['\""+treehouseBin+"\" return . && exit 42']\n")
	stdout, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "get", "--lease")
	if code != ExitFailure || stdout != "" {
		t.Fatalf("failed hook granted acquisition: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "reservation changed") || !strings.Contains(stderr, "exit 42") {
		t.Fatalf("takeover not reported: %s", stderr)
	}
	if strings.Contains(stderr, "treehouse return") {
		t.Fatalf("advice could release another holder's slot: %s", stderr)
	}
}

func TestGetStrictHooksReturnAdviceIsQuotedAndConditional(t *testing.T) {
	for name, getArgs := range map[string][]string{
		"slot in pool": nil,
		// Nothing but --root leads back to the pool from a slot outside it.
		"slot outside root": {"--worktree-path", "{repo_parent}/{repo}-{slot}"},
	} {
		t.Run(name, func(t *testing.T) {
			repoDir, homeDir := setupTestRepo(t)
			root := filepath.Join(t.TempDir(), "pool root")
			writeUserConfig(t, homeDir, "[hooks]\nfail_on_error = true\npost_create = [\"exit 42\"]\n")
			_, stderr, code := runTreehouse(t, repoDir, homeDir, nil, append([]string{"--root", root, "get", "--lease"}, getArgs...)...)
			if code != ExitFailure {
				t.Fatalf("exit=%d stderr=%s", code, stderr)
			}
			status, _, _ := runTreehouse(t, repoDir, homeDir, nil, "--root", root, "status", "--json")
			var slots []struct {
				Path    string `json:"path"`
				LeaseID string `json:"lease_id"`
			}
			if err := json.Unmarshal([]byte(status), &slots); err != nil || len(slots) != 1 || slots[0].LeaseID == "" {
				t.Fatalf("status: %v %s", err, status)
			}
			want := "treehouse return --if-lease-id " + slots[0].LeaseID + " --root " + quoteReturnPath(root) + " " + quoteReturnPath(slots[0].Path)
			if !strings.Contains(stderr, want) {
				t.Fatalf("stderr missing %q: %s", want, stderr)
			}
			if runtime.GOOS == "windows" {
				return
			}
			// The printed command works as pasted.
			advice := exec.Command("sh", "-c", `"$0" `+strings.TrimPrefix(want, "treehouse "), treehouseBin)
			advice.Dir = repoDir
			advice.Env = buildEnv(homeDir)
			if out, err := advice.CombinedOutput(); err != nil {
				t.Fatalf("advice failed: %v %s", err, out)
			}
		})
	}
}

func TestGetStrictHooksReturnAdviceRefusesLaterFailedAcquisition(t *testing.T) {
	repoDir, homeDir := setupTestRepo(t)
	failGet := func(file string) (slot string, advice []string) {
		t.Helper()
		writeUserConfig(t, homeDir, "[hooks]\nfail_on_error = true\npost_create = [\"echo partial > "+file+" && exit 42\"]\n")
		stdout, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "get", "--lease")
		if code != ExitFailure || stdout != "" {
			t.Fatalf("failed hook granted acquisition: exit=%d stdout=%q stderr=%s", code, stdout, stderr)
		}
		slot = failedSlot(t, repoDir, homeDir)
		for _, line := range strings.Split(stderr, "\n") {
			command, ok := strings.CutPrefix(strings.TrimSpace(line), "treehouse ")
			if !ok {
				continue
			}
			flags, ok := strings.CutSuffix(command, " "+quoteReturnPath(slot))
			if !ok {
				t.Fatalf("advice does not name %s: %s", slot, line)
			}
			// --force answers the confirmation, so only the lease condition
			// can protect the slot.
			return slot, append(strings.Fields(flags), "--force", slot)
		}
		t.Fatalf("no release command: %s", stderr)
		return "", nil
	}

	first, adviceA := failGet("a.txt")
	if _, stderr, code := runTreehouse(t, repoDir, homeDir, nil, "return", "--force", first); code != 0 {
		t.Fatalf("return failed: %s", stderr)
	}
	second, adviceB := failGet("b.txt")
	if second != first {
		t.Fatalf("second get used %s, want the returned slot %s", second, first)
	}

	if _, stderr, code := runTreehouse(t, repoDir, homeDir, nil, adviceA...); code == 0 || !strings.Contains(stderr, "lease identity does not match") {
		t.Fatalf("stale advice was not refused: exit=%d stderr=%s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(second, "b.txt")); err != nil {
		t.Fatalf("stale advice removed the later acquisition's files: %v", err)
	}
	if _, stderr, code := runTreehouse(t, repoDir, homeDir, nil, adviceB...); code != 0 {
		t.Fatalf("current advice was refused: exit=%d stderr=%s", code, stderr)
	}
}
