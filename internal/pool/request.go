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
	// Registration identifies the Git worktree. It is empty until a slot this
	// request creates has finished its checkout.
	Registration string `json:"registration,omitempty"`
	Phase        string `json:"phase"`
}

// StuckRequestError reports an idle slot reserved for an incomplete request
// that a retry cannot take over safely. The caller owns the release advice, which needs shell quoting.
type StuckRequestError struct {
	Path        string
	LeaseID     string
	LeaseHolder string
	// FirstCheckout means the slot's first checkout did not finish, so Git may
	// not have written an index and a plain return cannot detach it.
	FirstCheckout bool
	Err           error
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
	r.Base, r.Commit, r.PreviousHead, r.Phase, r.Registration = base, commit, previousHead, "checkout", ""
	if previousHead != "" {
		r.Registration = slotRegistration(wt.Path)
	}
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
// Anything else stays reserved. It never replaces or deletes a file that may
// have been written after the first attempt.
func resumeRequest(repoRoot, poolDir string, state State, wt *WorktreeEntry, opts acquireOptions) (LeaseInfo, bool, error) {
	r := wt.Request
	// The slot may be fine or in use, so do not suggest giving it up.
	stop := func(reason string) (LeaseInfo, bool, error) {
		return LeaseInfo{}, false, fmt.Errorf("cannot resume --request-id %q at %s: %s", r.ID, wt.Path, reason)
	}
	for i := range state.Worktrees {
		if other := &state.Worktrees[i]; other != wt && pathsOverlap(other.Path, wt.Path) {
			return stop(fmt.Sprintf("slot %s uses the same path; run 'treehouse status' and inspect both", other.Name))
		}
	}
	requester, err := acquisitionCommonGitDir(repoRoot)
	owner, ownerErr := os.Stat(r.CommonDir)
	if err != nil || ownerErr != nil || !os.SameFile(requester, owner) {
		return stop("cannot verify the same clone; retry from the clone that made the request")
	}
	checkout := r.Phase == "checkout"
	fresh := checkout && r.PreviousHead == ""
	registration := slotRegistration(wt.Path)
	// A copy of a moved slot names the same registration, which then points
	// back to the moved one.
	flavor, flavorErr := vcs.WorktreeBackendNameChecked(wt.Path)
	if !fresh && (registration == "" || registration != r.Registration || flavorErr != nil || flavor != "git") {
		return stop("its Git worktree registration is missing or not the reserved one (restoring the repository from a backup also changes it); run 'treehouse status' and inspect the slot")
	}
	if r.Phase == "complete" && wt.LeaseHolder == opts.leaseHolder && wt.SeedInventoryKnown {
		return leaseInfoFromEntry(*wt, r.Base), false, nil
	}
	if wt.LeaseHolder != acquisitionIncompleteLeaseHolder || (!checkout && r.Phase != "setup") {
		return stop("invalid acquisition state; run 'treehouse status' and inspect the slot")
	}
	if procs, err := findProcessesInWorktree(wt.Path); err != nil {
		return stop("process scan failed: " + err.Error())
	} else if len(procs) > 0 {
		return stop(fmt.Sprintf("worktree is busy: %v; retry after they exit", procs))
	}
	_, statErr := os.Lstat(wt.Path)
	missing := errors.Is(statErr, fs.ErrNotExist)
	if missing {
		// A worktree add that outlived Treehouse runs in the repository until
		// its checkout starts, so the scan of the slot cannot see it.
		if err := noGitRunning(repoRoot); err != nil {
			return stop(err.Error())
		}
	}
	// Only an incomplete request whose slot was just found idle gets here.
	refuse := func(reason string) (LeaseInfo, bool, error) {
		_, _, err := stop(reason)
		return LeaseInfo{}, false, &StuckRequestError{Path: wt.Path, LeaseID: wt.LeaseID, LeaseHolder: wt.LeaseHolder, FirstCheckout: fresh, Err: err}
	}
	if fresh && opts.apfsSharing {
		return refuse("cannot verify file sharing")
	}
	// restarted means this call ran the add or reset itself, so nothing after
	// that step, such as branch creation, can have happened yet.
	restarted := false
	if missing {
		// The parent was made before the reservation. Without it, something
		// else, such as an unmounted disk, hides the slot.
		if parent, err := os.Stat(filepath.Dir(wt.Path)); err != nil || !parent.IsDir() {
			return refuse("cannot verify the slot's parent directory")
		}
		if err := vcs.AddUnregisteredWorktree(repoRoot, wt.Path, r.Commit); err != nil {
			return refuse(err.Error())
		}
		restarted = true
	} else if fresh && !pathContains(poolDir, wt.Path) {
		// Another pool with the same worktree_path may have made this folder.
		return refuse("cannot verify who created a slot outside the pool directory")
	}
	if info, err := os.Lstat(wt.Path); err != nil || !info.IsDir() {
		return refuse("cannot verify the slot directory")
	}
	marker, err := os.Lstat(filepath.Join(wt.Path, ".git"))
	if err != nil || !marker.Mode().IsRegular() || vcs.WorktreeBackendName(wt.Path) != "git" {
		return refuse("cannot verify Git registration")
	}
	if candidate, err := acquisitionCommonGitDir(wt.Path); err != nil || !os.SameFile(requester, candidate) {
		return refuse("cannot verify the slot's clone")
	}
	unsafe := func() error {
		if reason := vcs.UncommittedWork(wt.Path); reason != "" {
			return errors.New(reason)
		}
		if dirty, err := vcs.IsDirty(wt.Path); err != nil || dirty {
			return errors.New("unverified or dirty index")
		}
		if reason := seededChanges(wt.Path, wt.SeededPaths); reason != "" {
			return errors.New(reason)
		}
		// Only at an unchanged base can checkout neither track an ignored file
		// nor stop ignoring it.
		if checkout && !restarted && r.Commit != r.PreviousHead {
			if unknown, err := vcs.HasUnseededBranchCreationOutput(wt.Path, wt.SeededPaths); err != nil || unknown {
				return errors.New("ignored files, or hooks that can write them, are present and the base is not the slot's old one")
			}
		}
		return nil
	}
	if checkout && !fresh {
		if atOld, err := vcs.WorktreeAtCommit(wt.Path, r.PreviousHead); err == nil && atOld {
			if safe, err := vcs.IsHeadMergedIntoRef(wt.Path, r.Commit); err != nil || !safe && !headMergedIntoRecordedBase(*wt, r.Base, r.PreviousHead) {
				return refuse("cannot verify that its old HEAD has landed")
			}
			// Also takes over a HEAD.lock proven to be Treehouse's own.
			if err := vcs.ResetWorktreeToRefVerified(wt.Path, r.Commit, r.PreviousHead, wt.SeededPaths, unsafe); err != nil {
				return refuse(err.Error())
			}
			restarted = true
		}
	}
	if err := vcs.HeadLockError(wt.Path); err != nil {
		return refuse(err.Error())
	}
	if !checkout && opts.branch != "" {
		branch, _, err := vcs.CheckedOutBranch(wt.Path)
		_, _, head, headErr := vcs.IsWorktreeSafeToReset(wt.Path, r.Base)
		if err != nil || headErr != nil || branch != opts.branch || head != r.Commit {
			return refuse("cannot verify the requested branch at the reserved commit")
		}
	} else if ok, err := vcs.WorktreeAtCommit(wt.Path, r.Commit); err != nil || !ok {
		return refuse("HEAD is not detached at the reserved commit")
	}
	if err := unsafe(); err != nil {
		return refuse(err.Error())
	}
	if !checkout {
		if !wt.SeedInventoryKnown {
			return refuse("unknown seed inventory")
		}
		return leaseInfoFromEntry(*wt, r.Base), true, nil
	}
	if opts.branch != "" && !restarted {
		return refuse("cannot verify branch creation")
	}
	paths, err := vcs.SeedWorktreeKeepingFiles(repoRoot, wt.Path, opts.includeManifest)
	if err != nil {
		return refuse(err.Error())
	}
	if opts.branch != "" {
		// Git refuses a branch that already exists.
		if err := createBranch(wt.Path, opts.branch); err != nil {
			return refuse(err.Error())
		}
	}
	wt.BaseBranch = opts.baseBranch
	setSeedInventory(wt, paths, true)
	r.beginSetup(wt.Path)
	if err := persistState(poolDir, state); err != nil {
		return LeaseInfo{}, false, err
	}
	return leaseInfoFromEntry(*wt, r.Base), true, nil
}

// beginSetup records that the checkout is finished and which worktree it is.
func (r *leaseRequestState) beginSetup(path string) {
	r.Phase, r.Registration = "setup", slotRegistration(path)
}

// slotRegistration identifies the Git worktree at path, or returns "". Git
// reuses a removed worktree's name, but writes commondir only when adding one.
func slotRegistration(path string) string {
	dir, linked, _ := linkedWorktreeGitDir(path)
	info, err := os.Stat(filepath.Join(dir, "commondir"))
	if !linked || err != nil {
		return ""
	}
	return fmt.Sprintf("%s@%d", dir, info.ModTime().UnixNano())
}

// pathsOverlap reports whether two slot paths are the same or nested. Neither
// has to exist, so letter case is ignored: the filesystem cannot be asked.
func pathsOverlap(a, b string) bool {
	for _, p := range []*string{&a, &b} {
		if canonical, err := canonicalPathPrefix(*p); err == nil {
			*p = canonical
		}
	}
	lowA, lowB := strings.ToLower(a), strings.ToLower(b)
	return pathContains(a, b) || pathContains(b, a) || pathContainsLexically(lowA, lowB) || pathContainsLexically(lowB, lowA)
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
