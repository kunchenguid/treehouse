package pool

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kunchenguid/treehouse/v3/internal/process"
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
	// CommonDir is the clone that made the request. It is the only ownership
	// proof while the slot directory does not exist yet.
	CommonDir string `json:"common_dir,omitempty"`
	// PreviousHead is the verified HEAD of a reused slot before its reset. It
	// is empty for a slot this request creates.
	PreviousHead string `json:"previous_head,omitempty"`
	Phase        string `json:"phase"`
}

// StuckRequestError reports a reserved slot that a retry cannot take over
// safely. The caller owns the release advice, which needs shell quoting.
type StuckRequestError struct {
	Path    string
	LeaseID string
	Err     error
}

func (e *StuckRequestError) Error() string { return e.Err.Error() }

func (e *StuckRequestError) Unwrap() error { return e.Err }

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

func (r *leaseRequestState) reserve(wt *WorktreeEntry, leaseID, base, commit, previousHead string) {
	r.Base, r.Commit, r.PreviousHead, r.Phase = base, commit, previousHead, "checkout"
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
		if match != nil || !wt.Leased || wt.LeaseID == "" || wt.Destroying || wt.OwnerPID != 0 {
			return nil, fmt.Errorf("conflicting state for --request-id %q at %s; run 'treehouse status' and inspect the lease", request.ID, wt.Path)
		}
		if wt.Request.Options != request.Options {
			return nil, fmt.Errorf("conflicting --request-id %q at %s: the options or lease holder differ from the first attempt; repeat the original ones, including --no-fetch and TREEHOUSE_LEASE_HOLDER", request.ID, wt.Path)
		}
		match = wt
	}
	if match == nil && recovered != "" {
		return nil, fmt.Errorf("cannot verify --request-id against recovered state at %s; run 'treehouse status', and if that slot stays quarantined, check it for work to keep and return it by name", recovered)
	}
	return match, nil
}

// resumeRequest runs under the pool lock, before fetch, branch checks or
// healing. It creates a slot directory that never came to exist, repeats the
// clean-only reset of a reused slot still at its old HEAD, finishes a clean,
// verified checkout, or restarts user setup from a known seed inventory.
// Anything else stays reserved.
func resumeRequest(repoRoot, poolDir string, state State, wt *WorktreeEntry, opts acquireOptions) (LeaseInfo, bool, error) {
	r := wt.Request
	refuse := func(reason string) (LeaseInfo, bool, error) {
		err := fmt.Errorf("cannot resume --request-id %q at %s: %s", r.ID, wt.Path, reason)
		return LeaseInfo{}, false, &StuckRequestError{Path: wt.Path, LeaseID: wt.LeaseID, Err: err}
	}
	// The slot may be fine, so do not suggest giving it up.
	wait := func(reason string) (LeaseInfo, bool, error) {
		return LeaseInfo{}, false, fmt.Errorf("cannot resume --request-id %q at %s: %s", r.ID, wt.Path, reason)
	}
	checkout := r.Phase == "checkout" && wt.LeaseHolder == acquisitionIncompleteLeaseHolder
	fresh := checkout && r.PreviousHead == ""
	if fresh && opts.apfsSharing {
		return refuse("cannot verify file sharing")
	}
	// restarted means this call ran the add or reset itself, so nothing after
	// that step, such as branch creation, can have happened yet.
	restarted := false
	if _, err := os.Lstat(wt.Path); fresh && errors.Is(err, fs.ErrNotExist) {
		requester, err := acquisitionCommonGitDir(repoRoot)
		owner, ownerErr := os.Stat(r.CommonDir)
		if err != nil || ownerErr != nil || !os.SameFile(requester, owner) {
			return wait("cannot verify the same clone; retry from the clone that made the request")
		}
		// The parent was made before the reservation. Without it, something
		// else, such as an unmounted disk, hides the slot.
		if parent, err := os.Stat(filepath.Dir(wt.Path)); err != nil || !parent.IsDir() {
			return refuse("cannot verify the slot's parent directory")
		}
		// A worktree add that outlived Treehouse runs in the repository until
		// its checkout starts, so the scan of the slot cannot see it.
		if err := noGitRunning(repoRoot); err != nil {
			return wait(err.Error())
		}
		if opts.branch != "" {
			if exists, err := vcs.LocalBranchExists(repoRoot, opts.branch); err != nil || exists {
				return refuse(fmt.Sprintf("branch %q already exists or cannot be checked", opts.branch))
			}
		}
		if err := vcs.AddUnregisteredWorktree(repoRoot, wt.Path, r.Commit); err != nil {
			return refuse(err.Error())
		}
		restarted = true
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
	if slotErr != nil {
		return refuse("cannot verify the slot's clone: " + slotErr.Error())
	}
	if err != nil || !os.SameFile(requester, candidate) {
		return wait("cannot verify the same clone; retry from the clone that made the request")
	}
	if r.Phase == "complete" && wt.LeaseHolder == opts.leaseHolder && wt.SeedInventoryKnown {
		return leaseInfoFromEntry(*wt, r.Base), false, nil
	}
	if wt.LeaseHolder != acquisitionIncompleteLeaseHolder || (r.Phase != "checkout" && r.Phase != "setup") {
		return refuse("invalid acquisition state")
	}
	if procs, err := findProcessesInWorktree(wt.Path); err != nil {
		return wait("process scan failed: " + err.Error())
	} else if len(procs) > 0 {
		return wait(fmt.Sprintf("worktree is busy: %v; retry after they exit", procs))
	}
	if checkout && !fresh {
		if atOld, err := vcs.WorktreeAtCommit(wt.Path, r.PreviousHead); err == nil && atOld {
			if opts.branch != "" {
				if exists, err := vcs.LocalBranchExists(repoRoot, opts.branch); err != nil || exists {
					return refuse(fmt.Sprintf("branch %q already exists or cannot be checked", opts.branch))
				}
			}
			if safe, err := vcs.IsHeadMergedIntoRef(wt.Path, r.Commit); err != nil || !safe && !headMergedIntoRecordedBase(*wt, r.Base, r.PreviousHead) {
				return refuse("cannot verify that its old HEAD has landed")
			}
			var seededPaths []string
			if wt.SeedInventoryKnown {
				seededPaths = wt.SeededPaths
			}
			// Also takes over a HEAD.lock proven to be Treehouse's own.
			if err := vcs.ResetWorktreeToRefVerified(wt.Path, r.Commit, r.PreviousHead, seededPaths, func() error {
				if reason := vcs.UncommittedWork(wt.Path); reason != "" {
					return errors.New(reason)
				}
				return nil
			}); err != nil {
				return refuse(err.Error())
			}
			setSeedInventory(wt, nil, false)
			restarted = true
		}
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
		if opts.branch != "" && !restarted {
			return refuse("cannot verify branch creation")
		}
		// Reused slots keep ignored files, such as build caches, on purpose.
		if fresh && !restarted {
			if unknown, err := vcs.HasUnseededBranchCreationOutput(wt.Path, nil); err != nil || unknown {
				return refuse("unverified checkout output")
			}
		}
		paths, err := seedWorktree(repoRoot, wt.Path, opts.includeManifest)
		if err != nil {
			return refuse(err.Error())
		}
		if opts.branch != "" {
			if err := createBranch(wt.Path, opts.branch); err != nil {
				return refuse(err.Error())
			}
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

func noGitRunning(repoRoot string) error {
	procs, err := process.UnprotectedProcessesInWorktree(repoRoot)
	if err != nil {
		return fmt.Errorf("process scan failed: %w", err)
	}
	for _, p := range procs {
		if name := strings.TrimSuffix(strings.ToLower(p.Name), ".exe"); name == "git" || name == "" {
			return fmt.Errorf("repository is busy: %v may still be creating the slot; retry after it exits", p)
		}
	}
	return nil
}
