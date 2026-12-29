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
