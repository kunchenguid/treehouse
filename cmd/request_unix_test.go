//go:build !windows

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Stop a real get and its Git/hook children as a group. Bound the hook,
// marker wait, concurrent call and pipe drains independently.
func TestLeaseRequestInterrupt(t *testing.T) {
	for _, tc := range []struct {
		phase                string
		strict, plain, dirty bool
	}{
		{phase: "checkout"},
		{phase: "setup"},
		{phase: "setup", strict: true},
		{phase: "checkout", dirty: true},
		{phase: "checkout", plain: true},
		{phase: "setup", plain: true},
	} {
		t.Run(fmt.Sprintf("%s/strict=%t/plain=%t/dirty=%t", tc.phase, tc.strict, tc.plain, tc.dirty), func(t *testing.T) {
			repo, home := setupTestRepo(t)
			config := "max_trees = 1\nbase_branch = \"main\"\n"
			blocker := `if [ ! -e "$HOME/entered" ]; then touch "$HOME/entered"; exec sleep 30; fi`
			if tc.phase == "checkout" {
				path := filepath.Join(repo, ".git", "hooks", "post-checkout")
				if err := os.WriteFile(path, []byte("#!/bin/sh\n"+blocker+"\n"), 0755); err != nil {
					t.Fatal(err)
				}
			} else {
				config += fmt.Sprintf("[hooks]\nfail_on_error = %t\npost_create = ['%s', 'echo ready > \"$HOME/ready\"']\n", tc.strict, blocker)
			}
			writeUserConfig(t, home, config)
			args := []string{"get", "--lease", "--json", "--no-fetch", "--lease-holder", "worker"}
			if !tc.plain {
				args = append(args, "--request-id", "job")
			}
			if tc.strict {
				args = append(args, "--branch", "strict-setup")
			}
			interruptGet(t, repo, home, args, tc.plain)
			out, stderr, code := runTreehouse(t, repo, home, nil, "status", "--json")
			var slots []statusJSONResult
			if code != 0 || json.Unmarshal([]byte(out), &slots) != nil || len(slots) != 1 {
				t.Fatalf("status: %s %s", out, stderr)
			}
			held := slots[0]
			if tc.plain {
				if (tc.phase == "checkout") != strings.HasPrefix(held.LeaseHolder, "quarantined:") || (tc.phase == "setup" && held.LeaseHolder != "worker") {
					t.Fatal(out)
				}
				if out, stderr, code := runTreehouse(t, repo, home, nil, args...); code != ExitFailure || out != "" || !strings.Contains(stderr, "max_trees") {
					t.Fatalf("plain retry: %d %q %s", code, out, stderr)
				}
				return
			}
			if held.LeaseID == "" || !strings.HasPrefix(held.LeaseHolder, "quarantined:") {
				t.Fatal(out)
			}
			if tc.dirty {
				path := filepath.Join(held.Path, "README.md")
				if err := os.WriteFile(path, []byte("keep"), 0644); err != nil {
					t.Fatal(err)
				}
				if out, stderr, code := runTreehouse(t, repo, home, nil, args...); code != ExitFailure || out != "" || !strings.Contains(stderr, "cannot resume") {
					t.Fatalf("unsafe retry: %d %q %s", code, out, stderr)
				}
				if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
					t.Fatal("lost edits")
				}
				return
			}
			retry := requestLease(t, repo, home, args[4:]...)
			if held.Path != retry.Path || retry.LeaseID != held.LeaseID || retry.LeaseHolder != "worker" {
				t.Fatalf("retry %+v after %+v", retry, held)
			}
			if tc.phase == "setup" {
				if _, err := os.Stat(filepath.Join(home, "ready")); err != nil {
					t.Fatal("setup did not finish")
				}
			}
		})
	}
}

func interruptGet(t *testing.T, repo, home string, args []string, plain bool) {
	t.Helper()
	first := exec.Command(treehouseBin, args...)
	first.Dir, first.Env = repo, buildEnv(home)
	first.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	first.WaitDelay = 2 * time.Second
	var stderr bytes.Buffer
	first.Stderr = &stderr
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- first.Wait() }()
	defer func() {
		if done == nil {
			return
		}
		if err := syscall.Kill(-first.Process.Pid, syscall.SIGKILL); err != nil {
			t.Errorf("kill process group: %v", err)
		}
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("first get exited successfully: %s", stderr.String())
			}
		case <-time.After(5 * time.Second):
			t.Error("get did not stop")
		}
	}()
	deadline := time.After(15 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(home, "entered")); err == nil {
			break
		}
		select {
		case err := <-done:
			done = nil
			t.Fatalf("get exited before hook: %v %s", err, stderr.String())
		case <-deadline:
			t.Fatal("get never reached hook")
		case <-time.After(20 * time.Millisecond):
		}
	}
	if plain {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	second := exec.CommandContext(ctx, treehouseBin, args...)
	second.Dir, second.Env = repo, buildEnv(home)
	second.WaitDelay = time.Second
	output, err := second.CombinedOutput()
	if err == nil || ctx.Err() != nil || !strings.Contains(string(output), "in progress") {
		t.Fatalf("concurrent retry: %v %s", err, output)
	}
}

// killGetAt runs a real get whose first matching git call kills the whole
// process group, before that git call runs or, with after, once it is done.
func killGetAt(t *testing.T, repo, home, call string, after bool, args ...string) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	run := ""
	if after {
		run = fmt.Sprintf("'%s' \"$@\"; ", git)
	}
	script := fmt.Sprintf("#!/bin/sh\ncase \" $* \" in *\" %s \"*) %stouch '%s/killed'; kill -9 0;; esac\nexec '%s' \"$@\"\n", call, run, bin, git)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	get := exec.CommandContext(ctx, treehouseBin, args...)
	get.Dir, get.Env = repo, buildEnv(home, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	get.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	get.WaitDelay = 2 * time.Second
	out, err := get.CombinedOutput()
	if _, statErr := os.Stat(filepath.Join(bin, "killed")); err == nil || ctx.Err() != nil || statErr != nil {
		t.Fatalf("get was not killed at %q: %v %s", call, err, out)
	}
}

func requestSlots(t *testing.T, repo, home string) []statusJSONResult {
	t.Helper()
	out, stderr, code := runTreehouse(t, repo, home, nil, "status", "--json")
	var slots []statusJSONResult
	if code != 0 || json.Unmarshal([]byte(out), &slots) != nil {
		t.Fatalf("status: %s %s", out, stderr)
	}
	return slots
}

func TestLeaseRequestKilledBeforeSlotExists(t *testing.T) {
	for _, branch := range []string{"", "topic"} {
		t.Run("branch="+branch, func(t *testing.T) {
			repo, home := setupTestRepo(t)
			writeUserConfig(t, home, "max_trees = 1\n")
			args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "job"}
			if branch != "" {
				args = append(args, "--branch", branch)
			}
			commit := gitCmd(t, repo, "rev-parse", "HEAD")
			killGetAt(t, repo, home, "worktree add", false, args...)
			held := requestSlots(t, repo, home)[0]
			if _, err := os.Lstat(held.Path); !os.IsNotExist(err) || held.LeaseID == "" {
				t.Fatalf("want a reservation without a folder: %+v %v", held, err)
			}
			// The retry must use the recorded commit, not today's base.
			gitCmd(t, repo, "commit", "--allow-empty", "-m", "later")
			lease := requestLease(t, repo, home, args[4:]...)
			if lease.Path != held.Path || lease.LeaseID != held.LeaseID {
				t.Fatalf("retry %+v after %+v", lease, held)
			}
			if head := gitCmd(t, lease.Path, "rev-parse", "HEAD"); head != commit {
				t.Fatalf("HEAD %s, want %s", head, commit)
			}
			if got := gitCmd(t, lease.Path, "branch", "--show-current"); strings.TrimSpace(got) != branch {
				t.Fatalf("branch %q, want %q", got, branch)
			}
		})
	}
}

// The base can move between the reservation and the first worktree add.
func TestLeaseRequestBaseMovesBeforeAdd(t *testing.T) {
	repo, home := setupTestRepo(t)
	writeUserConfig(t, home, `max_trees = 1
base_branch = "main"
[hooks]
post_create = ['if [ ! -e "$HOME/entered" ]; then touch "$HOME/entered"; kill -9 0; fi']
`)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	commit := gitCmd(t, repo, "rev-parse", "HEAD")
	tree := strings.TrimSpace(gitCmd(t, repo, "rev-parse", "HEAD^{tree}"))
	later := strings.TrimSpace(gitCmd(t, repo, "commit-tree", tree, "-p", "HEAD", "-m", "later"))
	bin := t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\ncase \" $* \" in *\" worktree add \"*) '%s' -C '%s' update-ref refs/remotes/origin/main %s;; esac\nexec '%s' \"$@\"\n", git, repo, later, git)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "job"}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	get := exec.CommandContext(ctx, treehouseBin, args...)
	get.Dir, get.Env = repo, buildEnv(home, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	get.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	get.WaitDelay = 2 * time.Second
	out, err := get.CombinedOutput()
	if _, statErr := os.Stat(filepath.Join(home, "entered")); err == nil || ctx.Err() != nil || statErr != nil {
		t.Fatalf("get was not killed in post_create: %v %s", err, out)
	}
	if head := strings.TrimSpace(gitCmd(t, repo, "rev-parse", "origin/main")); head != later {
		t.Fatalf("base did not move: %s", head)
	}
	held := requestSlots(t, repo, home)[0]
	if head := gitCmd(t, held.Path, "rev-parse", "HEAD"); head != commit {
		t.Errorf("HEAD %s, want the recorded %s", head, commit)
	}
	if lease := requestLease(t, repo, home, args[4:]...); lease.Path != held.Path || lease.LeaseID != held.LeaseID {
		t.Fatalf("retry %+v after %+v", lease, held)
	}
}

// addFilter commits a file whose checkout runs script as a smudge filter.
func addFilter(t *testing.T, repo, script string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "smudge")
	for name, body := range map[string]string{
		path:                                  "#!/bin/sh\n" + script + "\n",
		filepath.Join(repo, ".gitattributes"): "z.txt filter=stop\n",
		filepath.Join(repo, "z.txt"):          "last\n",
	} {
		if err := os.WriteFile(name, []byte(body), 0755); err != nil {
			t.Fatal(err)
		}
	}
	gitCmd(t, repo, "add", ".")
	gitCmd(t, repo, "commit", "-m", "filter")
	gitCmd(t, repo, "config", "filter.stop.smudge", "'"+path+"'")
	gitCmd(t, repo, "config", "filter.stop.clean", "cat")
	gitCmd(t, repo, "config", "filter.stop.required", "true")
}

// Git survives Treehouse, fails its checkout and removes its own folder.
func TestLeaseRequestGitOutlivesTreehouse(t *testing.T) {
	repo, home := setupTestRepo(t)
	writeUserConfig(t, home, "max_trees = 1\n")
	addFilter(t, repo, `[ ! -e "$HOME/entered" ] || exec cat
touch "$HOME/entered"
i=0; while [ ! -e "$HOME/go" ] && [ $i -lt 300 ]; do sleep 0.1; i=$((i+1)); done
exit 1`)
	args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "job"}
	get := exec.Command(treehouseBin, args...)
	get.Dir, get.Env = repo, buildEnv(home)
	get.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := get.Start(); err != nil {
		t.Fatal(err)
	}
	group := get.Process.Pid
	t.Cleanup(func() { _ = syscall.Kill(-group, syscall.SIGKILL) })
	waitFor(t, "filter", func() bool {
		_, err := os.Stat(filepath.Join(home, "entered"))
		return err == nil
	})
	if err := get.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = get.Wait()
	if out, stderr, code := runTreehouse(t, repo, home, nil, args...); code != ExitFailure || out != "" || !strings.Contains(stderr, "busy") || strings.Contains(stderr, "treehouse return") {
		t.Fatalf("retry beside live git: %d %q %s", code, out, stderr)
	}
	held := requestSlots(t, repo, home)[0]
	if err := os.WriteFile(filepath.Join(home, "go"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "git to exit", func() bool { return syscall.Kill(-group, 0) != nil })
	if _, err := os.Lstat(held.Path); !os.IsNotExist(err) {
		t.Fatalf("git left its folder: %v", err)
	}
	if lease := requestLease(t, repo, home, args[4:]...); lease.Path != held.Path || lease.LeaseID != held.LeaseID {
		t.Fatalf("retry %+v after %+v", lease, held)
	}
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !done(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// killFirstCheckout kills Git and Treehouse while Git writes the files of a new
// slot, and returns that slot.
func killFirstCheckout(t *testing.T, repo, home string, args []string) statusJSONResult {
	t.Helper()
	addFilter(t, repo, `kill -9 0`)
	get := exec.Command(treehouseBin, args...)
	get.Dir, get.Env = repo, buildEnv(home)
	get.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := get.Run(); err == nil {
		t.Fatal("get survived the filter")
	}
	held := requestSlots(t, repo, home)[0]
	if _, err := os.Stat(filepath.Join(held.Path, "README.md")); err != nil {
		t.Fatalf("want a partly written tree: %v", err)
	}
	gitCmd(t, repo, "config", "filter.stop.smudge", "cat")
	return held
}

func TestLeaseRequestRefusesHalfWrittenTree(t *testing.T) {
	repo, home := setupTestRepo(t)
	writeUserConfig(t, home, "max_trees = 1\n")
	args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "job"}
	held := killFirstCheckout(t, repo, home, args)
	out, stderr, code := runTreehouse(t, repo, home, nil, args...)
	if code != ExitFailure || out != "" || !strings.Contains(stderr, returnLeaseCommand(held.LeaseID, held.LeaseHolder, held.Path)) {
		t.Fatalf("half-written tree: %d %q %s", code, out, stderr)
	}
	if after := requestSlots(t, repo, home)[0]; after.LeaseID != held.LeaseID || after.LeaseHolder != held.LeaseHolder {
		t.Fatalf("reservation changed: %+v after %+v", after, held)
	}
	// A folder that was moved away is not one that never existed.
	if err := os.Rename(held.Path, held.Path+"-moved"); err != nil {
		t.Fatal(err)
	}
	if out, stderr, code := runTreehouse(t, repo, home, nil, args...); code != ExitFailure || out != "" || !strings.Contains(stderr, "is a missing but ") {
		t.Fatalf("moved slot: %d %q %s", code, out, stderr)
	}
	if _, err := os.Lstat(held.Path); !os.IsNotExist(err) {
		t.Fatalf("recreated a moved slot: %v", err)
	}
	if _, stderr, code := runTreehouse(t, repo, home, nil, "return", "--if-lease-id", held.LeaseID, "--if-lease-holder", held.LeaseHolder, held.Path); code != 0 {
		t.Fatalf("advised return: %s", stderr)
	}
}

// Git had no index yet, so only the --force step of the advice frees the slot.
func TestLeaseRequestReleasesHalfWrittenTree(t *testing.T) {
	repo, home := setupTestRepo(t)
	writeUserConfig(t, home, "max_trees = 1\n")
	args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "job"}
	held := killFirstCheckout(t, repo, home, args)
	refuseRetry(t, repo, home, args, returnLeaseCommand(held.LeaseID, held.LeaseHolder, held.Path)+
		"\nIf that cannot detach a half-written slot, run it again with --force, which discards every file in the slot without asking.\n")
	lock := strings.TrimSpace(gitCmd(t, held.Path, "rev-parse", "--path-format=absolute", "--git-path", "index.lock"))
	if err := os.Remove(lock); err != nil {
		t.Fatalf("want a stale index.lock: %v", err)
	}
	if _, stderr, code := runTreehouse(t, repo, home, nil, "return", "--force", "--if-lease-id", held.LeaseID, "--if-lease-holder", held.LeaseHolder, held.Path); code != 0 {
		t.Fatalf("advised return with --force: %s", stderr)
	}
	if freed := requestSlots(t, repo, home)[0]; freed.LeaseID != "" || freed.Status != "available" {
		t.Fatalf("slot not freed: %+v", freed)
	}
	lease := requestLease(t, repo, home, args[4:]...)
	if lease.Path != held.Path || lease.LeaseID == held.LeaseID {
		t.Fatalf("new request %+v after %+v", lease, held)
	}
	if data, err := os.ReadFile(filepath.Join(lease.Path, "z.txt")); err != nil || string(data) != "last\n" {
		t.Fatalf("incomplete slot: %q %v", data, err)
	}
}

func TestLeaseRequestKilledReuse(t *testing.T) {
	const beforeReset, readTree = "extensions.refStorage", "read-tree --reset"
	for _, tc := range []struct {
		name, call             string
		moved, ignored, branch bool
		after, refuse          bool
	}{
		{name: "before reset", call: beforeReset, moved: true},
		{name: "before reset with branch", call: beforeReset, moved: true, branch: true},
		{name: "own HEAD lock", call: readTree, moved: true},
		{name: "ignored file before reset", call: beforeReset, ignored: true},
		{name: "ignored file before seeding", call: "ls-tree -z", moved: true, ignored: true, refuse: true},
		{name: "half reset", call: readTree, moved: true, after: true, refuse: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, home := setupTestRepo(t)
			writeUserConfig(t, home, "max_trees = 1\n")
			if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("cache/\n"), 0644); err != nil {
				t.Fatal(err)
			}
			gitCmd(t, repo, "add", ".")
			gitCmd(t, repo, "commit", "-m", "ignore")
			slot := requestLease(t, repo, home).Path
			cache := filepath.Join(slot, "cache", "x")
			if tc.ignored {
				if err := os.MkdirAll(filepath.Dir(cache), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(cache, []byte("warm"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if _, stderr, code := runTreehouse(t, repo, home, nil, "return", slot); code != 0 {
				t.Fatal(stderr)
			}
			if tc.moved {
				if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("ahead\n"), 0644); err != nil {
					t.Fatal(err)
				}
				gitCmd(t, repo, "commit", "-am", "ahead")
			}
			args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "job"}
			if tc.branch {
				args = append(args, "--branch", "topic")
			}
			killGetAt(t, repo, home, tc.call, tc.after, args...)
			held := requestSlots(t, repo, home)[0]
			if held.LeaseID == "" || held.Path != slot {
				t.Fatalf("not reserved: %+v", held)
			}
			if tc.refuse {
				stderr := refuseRetry(t, repo, home, args, "cannot resume")
				if advice := returnLeaseCommand(held.LeaseID, held.LeaseHolder, held.Path); !strings.HasSuffix(strings.TrimSpace(stderr), advice) {
					t.Fatalf("a reused slot can be detached, so the message must end with %q: %s", advice, stderr)
				}
				if data, err := os.ReadFile(cache); tc.ignored && (err != nil || string(data) != "warm") {
					t.Fatalf("lost ignored file: %q %v", data, err)
				}
				return
			}
			lease := requestLease(t, repo, home, args[4:]...)
			if lease.Path != slot || lease.LeaseID != held.LeaseID {
				t.Fatalf("retry %+v after %+v", lease, held)
			}
			if head, want := gitCmd(t, slot, "rev-parse", "HEAD"), gitCmd(t, repo, "rev-parse", "HEAD"); head != want {
				t.Fatalf("HEAD %s, want %s", head, want)
			}
			if got := strings.TrimSpace(gitCmd(t, slot, "branch", "--show-current")); (got == "topic") != tc.branch {
				t.Fatalf("branch %q", got)
			}
			if data, err := os.ReadFile(cache); tc.ignored && (err != nil || string(data) != "warm") {
				t.Fatalf("lost ignored file: %q %v", data, err)
			}
		})
	}
}

func refuseRetry(t *testing.T, repo, home string, args []string, want string) string {
	t.Helper()
	out, stderr, code := runTreehouse(t, repo, home, nil, args...)
	if code != ExitFailure || out != "" || !strings.Contains(stderr, want) {
		t.Fatalf("want a refusal with %q: %d %q %s", want, code, out, stderr)
	}
	return stderr
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

// Two templates can name one path for different slots. The path of a request
// is taken even while its folder does not exist.
func TestLeaseRequestKeepsAbsentPath(t *testing.T) {
	for _, keyed := range []bool{false, true} {
		t.Run(fmt.Sprintf("keyed=%t", keyed), func(t *testing.T) {
			repo, home := setupTestRepo(t)
			template := func(leaf string) {
				writeUserConfig(t, home, "max_trees = 4\nworktree_path = '{repo_parent}/{repo}-"+leaf+"'\n")
			}
			args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "A"}
			template("{slot}2")
			killGetAt(t, repo, home, "worktree add", false, args...)
			held := requestSlots(t, repo, home)[0]
			template("1{slot}")
			var flags []string
			if keyed {
				flags = []string{"--request-id", "B"}
			}
			other := requestLease(t, repo, home, flags...)
			if filepath.Base(held.Path) != "myrepo-12" || filepath.Base(other.Path) != "myrepo-13" {
				t.Fatalf("reserved %s, then leased %s", held.Path, other.Path)
			}
			template("{slot}2")
			if lease := requestLease(t, repo, home, args[4:]...); lease.Path != held.Path || lease.LeaseID != held.LeaseID {
				t.Fatalf("retry %+v after %+v", lease, held)
			}
		})
	}
}

// Another pool can use the same template and does not see the reservation.
func TestLeaseRequestRefusesOtherPoolsSlot(t *testing.T) {
	repo, home := setupTestRepo(t)
	writeUserConfig(t, home, "worktree_path = '{repo_parent}/{repo}-{slot}'\n")
	args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "A"}
	killGetAt(t, repo, home, "worktree add", false, args...)
	held := requestSlots(t, repo, home)[0]
	out, stderr, code := runTreehouse(t, repo, home, nil, "--root", filepath.Join(home, "other"), "get", "--lease", "--no-fetch")
	if code != 0 || strings.TrimSpace(out) != held.Path {
		t.Fatalf("other pool: %d %q %s", code, out, stderr)
	}
	refuseRetry(t, repo, home, args, "outside the pool directory")
}

// The clone, path, HEAD and even the Git name of a worktree can match without
// it being the reserved one.
func TestLeaseRequestRefusesReplacedWorktree(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		complete, moved, copied bool
	}{{name: "reuse moved", moved: true}, {name: "reuse removed"}, {name: "complete removed", complete: true}, {name: "complete moved and copied back", complete: true, moved: true, copied: true}} {
		t.Run(tc.name, func(t *testing.T) {
			repo, home := setupTestRepo(t)
			writeUserConfig(t, home, "max_trees = 1\n")
			args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "job"}
			slot := requestLease(t, repo, home, args[4:]...).Path
			old := strings.TrimSpace(gitCmd(t, slot, "rev-parse", "HEAD"))
			if !tc.complete {
				if _, stderr, code := runTreehouse(t, repo, home, nil, "return", slot); code != 0 {
					t.Fatal(stderr)
				}
				writeFiles(t, repo, map[string]string{"README.md": "ahead\n"})
				gitCmd(t, repo, "commit", "-am", "ahead")
				killGetAt(t, repo, home, "extensions.refStorage", false, args...)
			}
			if tc.copied {
				if err := os.CopyFS(slot+"-copy", os.DirFS(slot)); err != nil {
					t.Fatal(err)
				}
			}
			if tc.moved {
				gitCmd(t, repo, "worktree", "move", slot, slot+"-moved")
			} else {
				gitCmd(t, repo, "worktree", "remove", "--force", slot)
			}
			if tc.copied {
				if err := os.Rename(slot+"-copy", slot); err != nil {
					t.Fatal(err)
				}
				writeFiles(t, slot, map[string]string{"README.md": "copy"})
				writeFiles(t, slot+"-moved", map[string]string{"README.md": "moved"})
			} else {
				gitCmd(t, repo, "worktree", "add", "--detach", slot, old)
			}
			statePath := filepath.Join(filepath.Dir(filepath.Dir(slot)), "treehouse-state.json")
			before, err := os.ReadFile(statePath)
			if err != nil {
				t.Fatal(err)
			}
			if stderr := refuseRetry(t, repo, home, args, "registration"); strings.Contains(stderr, "treehouse return") {
				t.Fatalf("suggested releasing another worktree: %s", stderr)
			}
			if head := strings.TrimSpace(gitCmd(t, slot, "rev-parse", "HEAD")); head != old {
				t.Fatalf("reset another worktree to %s", head)
			}
			if after, err := os.ReadFile(statePath); err != nil || !bytes.Equal(after, before) {
				t.Fatalf("pool state changed: %v\n%s\nwas\n%s", err, after, before)
			}
			if tc.copied {
				for dir, want := range map[string]string{slot: "copy", slot + "-moved": "moved"} {
					if data, err := os.ReadFile(filepath.Join(dir, "README.md")); err != nil || string(data) != want {
						t.Fatalf("%s: %q %v", dir, data, err)
					}
				}
			}
		})
	}
}

// Files written between the kill and the retry belong to someone.
func TestLeaseRequestKeepsLaterFiles(t *testing.T) {
	const beforeReset, beforeSeeding = "extensions.refStorage", "ls-files -z"
	for _, tc := range []struct {
		name, call, file string
		moved, same      bool
	}{
		{name: "tracked by the new base", call: beforeReset, file: "cache/tracked", moved: true},
		{name: "not ignored by the new base", call: beforeReset, file: "old/x", moved: true},
		{name: "seed destination", call: beforeReset, file: "local.env"},
		{name: "seed destination after the reset", call: beforeSeeding, file: "local.env", moved: true},
		{name: "unchanged seed and cache", call: beforeReset, file: "cache/x", same: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, home := setupTestRepo(t)
			writeUserConfig(t, home, "max_trees = 1\n")
			writeFiles(t, repo, map[string]string{".gitignore": "cache/\nold/\n*.env\n", ".worktreeinclude": "*.env\n", "local.env": "main"})
			gitCmd(t, repo, "add", ".")
			gitCmd(t, repo, "commit", "-m", "ignore")
			slot := requestLease(t, repo, home).Path
			if _, stderr, code := runTreehouse(t, repo, home, nil, "return", slot); code != 0 {
				t.Fatal(stderr)
			}
			if tc.moved {
				writeFiles(t, repo, map[string]string{".gitignore": "cache/\n*.env\n", "cache/tracked": "base"})
				gitCmd(t, repo, "add", "-f", ".gitignore", "cache/tracked")
				gitCmd(t, repo, "commit", "-m", "ahead")
			}
			args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "job"}
			killGetAt(t, repo, home, tc.call, false, args...)
			held := requestSlots(t, repo, home)[0]
			writeFiles(t, slot, map[string]string{tc.file: "later"})
			if tc.same {
				if lease := requestLease(t, repo, home, args[4:]...); lease.LeaseID != held.LeaseID {
					t.Fatalf("retry %+v after %+v", lease, held)
				}
				if data, err := os.ReadFile(filepath.Join(slot, "local.env")); err != nil || string(data) != "main" {
					t.Fatalf("not seeded: %q %v", data, err)
				}
			} else {
				refuseRetry(t, repo, home, args, "cannot resume")
			}
			if data, err := os.ReadFile(filepath.Join(slot, tc.file)); err != nil || string(data) != "later" {
				t.Fatalf("lost a later file: %q %v", data, err)
			}
			if after := requestSlots(t, repo, home)[0]; after.LeaseID != held.LeaseID {
				t.Fatalf("reservation changed: %+v after %+v", after, held)
			}
		})
	}
}

// A reset that fails while Treehouse is alive may already have written files
// that git status does not show, so the slot must not become available.
func TestLeaseRequestKeepsPartialReset(t *testing.T) {
	repo, home := setupTestRepo(t)
	writeUserConfig(t, home, "max_trees = 2\n")
	writeFiles(t, repo, map[string]string{".gitignore": "cache/\n"})
	gitCmd(t, repo, "add", ".")
	gitCmd(t, repo, "commit", "-m", "ignore")
	slot := requestLease(t, repo, home).Path
	if _, stderr, code := runTreehouse(t, repo, home, nil, "return", slot); code != 0 {
		t.Fatal(stderr)
	}
	old := strings.TrimSpace(gitCmd(t, repo, "rev-parse", "HEAD"))
	addFilter(t, repo, "mkdir -p cache; echo partial > cache/x; exit 1")
	args := []string{"get", "--lease", "--json", "--no-fetch", "--request-id", "job"}
	refuseRetry(t, repo, home, args, "stays reserved")
	if _, err := os.Stat(filepath.Join(slot, "cache", "x")); err != nil {
		t.Fatalf("want partial output: %v", err)
	}
	slots := requestSlots(t, repo, home)
	if len(slots) != 1 || slots[0].Path != slot || slots[0].LeaseID == "" {
		t.Fatalf("reservation lost: %+v", slots)
	}
	gitCmd(t, repo, "reset", "--hard", old)
	if other := requestLease(t, repo, home); other.Path == slot {
		t.Fatal("handed out a partly reset slot")
	}
	refuseRetry(t, repo, home, args, "cannot resume")
}
