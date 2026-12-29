package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func requestLease(t *testing.T, repo, home string, args ...string) leaseJSONResult {
	t.Helper()
	out, stderr, code := runTreehouse(t, repo, home, nil, append([]string{"get", "--lease", "--json", "--no-fetch"}, args...)...)
	var result leaseJSONResult
	if code != 0 || json.Unmarshal([]byte(out), &result) != nil || result.LeaseID == "" {
		t.Fatalf("get: exit=%d stdout=%q stderr=%s", code, out, stderr)
	}
	return result
}

func TestLeaseRequestReplay(t *testing.T) {
	repo, home := setupTestRepo(t)
	writeUserConfig(t, home, "[hooks]\npost_create = ['echo ran >> count']\n")
	args := []string{"--request-id", "A", "--lease-holder", "worker", "--branch", "topic"}
	first := requestLease(t, repo, home, args...)
	// A completed lease may have valuable edits and a branch that now exists.
	file := filepath.Join(first.Path, "README.md")
	if err := os.WriteFile(file, []byte("edited"), 0644); err != nil {
		t.Fatal(err)
	}
	if replay := requestLease(t, repo, home, args...); replay != first {
		t.Fatalf("first %+v, retry %+v", first, replay)
	}
	for _, flags := range [][]string{
		{"--request-id", "A"}, {"--lease", "--request-id="}, {"--lease", "--request-id", " "},
		{"--lease", "--request-id", "A", "--lease-holder", "other", "--branch", "topic"},
		{"--lease", "--request-id", "A", "--lease-holder", "worker"},
	} {
		if out, stderr, code := runTreehouse(t, repo, home, nil, append([]string{"get", "--no-fetch"}, flags...)...); code != ExitFailure || out != "" || !strings.Contains(stderr, "--request-id") {
			t.Fatalf("%v: exit=%d stdout=%q stderr=%s", flags, code, out, stderr)
		}
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "edited" {
		t.Fatalf("lost work: %q %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(first.Path, "count")); err != nil || strings.Count(string(data), "ran") != 1 {
		t.Fatalf("hook reran: %q %v", data, err)
	}
	other := requestLease(t, repo, home, "--request-id", "B", "--lease-holder", "worker")
	if other.Path == first.Path || other.LeaseID == first.LeaseID {
		t.Fatal("matched by holder")
	}
}

func TestLeaseRequestLifetime(t *testing.T) {
	repo, home := setupTestRepo(t)
	writeUserConfig(t, home, "max_trees = 1\n")
	first := requestLease(t, repo, home, "--request-id", "A")
	if _, stderr, code := runTreehouse(t, repo, home, nil, "return", "--if-lease-id", first.LeaseID, first.Path); code != 0 {
		t.Fatal(stderr)
	}
	next := requestLease(t, repo, home, "--request-id", "A")
	if next.Path != first.Path || next.LeaseID == first.LeaseID {
		t.Fatalf("new lease %+v after %+v", next, first)
	}
	if retry := requestLease(t, repo, home, "--request-id", "A"); retry != next {
		t.Fatal("did not replay reused slot")
	}
}

// A reset that fails while Treehouse is alive must not reserve the slot: get
// moves on to another one, as it does without an ID.
func TestLeaseRequestSkipsLockedSlot(t *testing.T) {
	for _, lock := range []string{"HEAD", "index"} {
		t.Run(lock, func(t *testing.T) {
			repo, home := setupTestRepo(t)
			writeUserConfig(t, home, "max_trees = 2\n")
			idle := requestLease(t, repo, home).Path
			if _, stderr, code := runTreehouse(t, repo, home, nil, "return", idle); code != 0 {
				t.Fatal(stderr)
			}
			path := strings.TrimSpace(gitCmd(t, idle, "rev-parse", "--path-format=absolute", "--git-path", lock)) + ".lock"
			if err := os.WriteFile(path, nil, 0644); err != nil {
				t.Fatal(err)
			}
			gitCmd(t, repo, "commit", "--allow-empty", "-m", "ahead")
			lease := requestLease(t, repo, home, "--request-id", "job")
			if lease.Path == idle {
				t.Fatal("leased the locked slot")
			}
			if retry := requestLease(t, repo, home, "--request-id", "job"); retry != lease {
				t.Fatalf("retry %+v after %+v", retry, lease)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if next := requestLease(t, repo, home); next.Path != idle {
				t.Fatalf("idle slot was not left free: %+v", next)
			}
		})
	}
}
