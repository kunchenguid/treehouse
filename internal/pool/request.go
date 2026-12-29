package pool

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/kunchenguid/treehouse/v3/internal/vcs"
)

// LeaseRequest holds a nonblocking OS lock from before lookup through CLI
// output. The pool lock alone is released around hooks, and a blocking wait
// could turn a concurrent attempt into a successful replay.
type LeaseRequest struct {
	id      string
	release func()
}

func BeginLeaseRequest(poolDir, id string) (*LeaseRequest, error) {
	if !utf8.ValidString(id) {
		return nil, fmt.Errorf("--request-id must be valid UTF-8")
	}
	if err := os.MkdirAll(poolDir, 0755); err != nil {
		return nil, err
	}
	release, err := tryRequestLock(poolDir, sha256.Sum256([]byte(id)))
	if err != nil {
		return nil, fmt.Errorf("--request-id %q is in progress or cannot be locked: %w", id, err)
	}
	return &LeaseRequest{id, release}, nil
}

func (r *LeaseRequest) Close() {
	if r.release != nil {
		r.release()
		r.release = nil
	}
}

type leaseRequestState struct {
	ID      string `json:"id"`
	Options string `json:"options"`
	Base    string `json:"base"`
	Commit  string `json:"commit"`
	Phase   string `json:"phase"`
}

// Record the effective options, including the contents of an explicit seed
// manifest, without storing the manifest itself. User hooks are read afresh.
func requestOptions(options AcquireOptions, holder string) string {
	options.Request = nil
	data, _ := json.Marshal(struct {
		Options AcquireOptions
		Holder  string
	}{options, holder})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (r *leaseRequestState) reserve(wt *WorktreeEntry, leaseID, base, commit string) {
	r.Base, r.Commit, r.Phase = base, commit, "checkout"
	wt.Request = r
	wt.Leased = true
	wt.LeaseID = leaseID
	wt.LeaseHolder = acquisitionIncompleteLeaseHolder
	wt.LeasedAt = time.Now()
}

func findRequest(state *State, request *leaseRequestState) (*WorktreeEntry, error) {
	var match *WorktreeEntry
	var recovered string
	for i := range state.Worktrees {
		wt := &state.Worktrees[i]
		if wt.LeaseHolder == RecoveredLeaseHolder {
			recovered = wt.Path
		}
		if wt.Request == nil || wt.Request.ID != request.ID {
			continue
		}
		if match != nil || wt.Request.Options != request.Options || !wt.Leased || wt.LeaseID == "" || wt.Destroying || wt.OwnerPID != 0 {
			return nil, fmt.Errorf("conflicting --request-id %q at %s; inspect the lease", request.ID, wt.Path)
		}
		match = wt
	}
	if match == nil && recovered != "" {
		return nil, fmt.Errorf("cannot verify --request-id against recovered state at %s; inspect the pool", recovered)
	}
	return match, nil
}

// resumeRequest runs under the pool lock, before fetch, branch checks or
// healing. Never reset a retry. Only finish a clean, verified checkout, or
// restart user setup from a known seed inventory.
func resumeRequest(repoRoot, poolDir string, state State, wt *WorktreeEntry, opts acquireOptions) (LeaseInfo, bool, error) {
	r := wt.Request
	refuse := func(reason string) (LeaseInfo, bool, error) {
		return LeaseInfo{}, false, fmt.Errorf("cannot resume --request-id %q at %s: %s; inspect the reserved slot", r.ID, wt.Path, reason)
	}
	if info, err := os.Lstat(wt.Path); err != nil || !info.IsDir() {
		return refuse("cannot verify the slot directory")
	}
	marker, err := os.Lstat(filepath.Join(wt.Path, ".git"))
	if err != nil || !marker.Mode().IsRegular() || vcs.WorktreeBackendName(wt.Path) != "git" {
		return refuse("cannot verify Git registration")
	}
	requester, err := acquisitionCommonGitDir(repoRoot)
	candidate, slotErr := acquisitionCommonGitDir(wt.Path)
	if err != nil || slotErr != nil || !os.SameFile(requester, candidate) {
		return refuse("cannot verify the same clone")
	}
	if r.Phase == "complete" && wt.LeaseHolder == opts.leaseHolder && wt.SeedInventoryKnown {
		return leaseInfoFromEntry(*wt, r.Base), false, nil
	}
	if wt.LeaseHolder != acquisitionIncompleteLeaseHolder || (r.Phase != "checkout" && r.Phase != "setup") {
		return refuse("invalid acquisition state")
	}
	if procs, err := findProcessesInWorktree(wt.Path); err != nil {
		return refuse("process scan failed: " + err.Error())
	} else if len(procs) > 0 {
		return refuse("worktree is busy")
	}
	if err := vcs.HeadLockError(wt.Path); err != nil {
		return refuse(err.Error())
	}
	if r.Phase == "setup" && opts.branch != "" {
		branch, _, err := vcs.CheckedOutBranch(wt.Path)
		_, _, head, headErr := vcs.IsWorktreeSafeToReset(wt.Path, r.Base)
		if err != nil || headErr != nil || branch != opts.branch || head != r.Commit {
			return refuse("cannot verify the requested branch at the reserved commit")
		}
	} else if ok, err := vcs.WorktreeAtCommit(wt.Path, r.Commit); err != nil || !ok {
		return refuse("HEAD is not detached at the reserved commit")
	}
	if reason := vcs.UncommittedWork(wt.Path); reason != "" {
		return refuse(reason)
	}
	if dirty, err := vcs.IsDirty(wt.Path); err != nil || dirty {
		return refuse("unverified or dirty index")
	}
	if reason := seededChanges(wt.Path, wt.SeededPaths); reason != "" {
		return refuse(reason)
	}
	if r.Phase == "checkout" {
		if opts.branch != "" || opts.apfsSharing {
			return refuse("cannot verify branch creation or file sharing")
		}
		if unknown, err := vcs.HasUnseededBranchCreationOutput(wt.Path, nil); err != nil || unknown {
			return refuse("unverified checkout output")
		}
		paths, err := seedWorktree(repoRoot, wt.Path, opts.includeManifest)
		if err != nil {
			return refuse(err.Error())
		}
		wt.BaseBranch = opts.baseBranch
		setSeedInventory(wt, paths, true)
		r.Phase = "setup"
		if err := persistState(poolDir, state); err != nil {
			return LeaseInfo{}, false, err
		}
	} else if !wt.SeedInventoryKnown {
		return refuse("unknown seed inventory")
	}
	return leaseInfoFromEntry(*wt, r.Base), true, nil
}
