package pool

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/kunchenguid/treehouse/v3/internal/vcs"
)

type WorktreeEntry struct {
	Name           string    `json:"name"`
	Path           string    `json:"path"`
	CreatedAt      time.Time `json:"created_at"`
	Destroying     bool      `json:"destroying,omitempty"`
	OwnerPID       int32     `json:"owner_pid,omitempty"`
	OwnerStartedAt int64     `json:"owner_started_at,omitempty"`
	// Leased marks a worktree as durably reserved by an external consumer that
	// keeps no live process inside it. Unlike OwnerPID/OwnerStartedAt (which are
	// process-derived and self-heal when the owner dies), a lease persists until
	// it is explicitly released by `treehouse return`. A missing field decodes to
	// false, so pre-lease state files keep today's behavior.
	Leased bool `json:"leased,omitempty"`
	// LeaseID is an immutable identity for one lease, or for the provisional
	// reservation held while strict post_create hooks run. A request ID reserves
	// the final lease ID before checkout. Other incomplete
	// acquisitions have none, nor do leases from a Treehouse version that
	// predates lease IDs or from conservative recovery of a corrupt state file.
	LeaseID string `json:"lease_id,omitempty"`
	// Request is present only for an opt-in acquisition, through return.
	Request *leaseRequestState `json:"request,omitempty"`
	// LeaseHolder is an optional human-readable label for who holds the lease.
	LeaseHolder string `json:"lease_holder,omitempty"`
	// LeasedAt records when the lease was taken.
	LeasedAt time.Time `json:"leased_at,omitempty,omitzero"`
	// BaseBranch is the EXPLICITLY requested base this slot was last cut from,
	// empty for an inferred acquisition. Release parks the slot back on it so
	// the next acquire naming the same base can recycle it. Only an explicit
	// base is recorded: prune and destroy give a slot a second reading against
	// this field, and recording an inferred default here would widen what they
	// delete for pools that never opted in.
	BaseBranch string `json:"base_branch,omitempty"`
	// SeededPaths is the trusted inventory of ignored files copied for this
	// acquisition. It must live outside the mutable worktree so reset cannot be
	// bypassed by changing or committing .worktreeinclude there.
	SeededPaths []string `json:"seeded_paths,omitempty"`
	// SeedInventoryKnown distinguishes a verified empty inventory from an
	// incomplete or recovered acquisition that must fail closed.
	SeedInventoryKnown  bool   `json:"seed_inventory_known,omitempty"`
	SeedInventoryDigest string `json:"seed_inventory_digest,omitempty"`
	SeedBackend         string `json:"seed_backend,omitempty"`
	SeedAuthIdentity    string `json:"seed_auth_identity,omitempty"`
	// RecoveryError records why this entry could not be recovered from disk
	// during a state-file recovery scan: its .git/.jj marker exists but could
	// not be resolved (a dangling or self-referential symlink, a permission
	// failure). The entry is otherwise a normal recovered entry - leased so
	// Acquire and prune skip it - but List reports it as damaged with this
	// reason, so a skipped slot is visible and never reads as available or an
	// ordinarily leased home.
	RecoveryError string `json:"recovery_error,omitempty"`
	// RecoveryReason records why automatic recovery kept a recovered lease
	// quarantined; clearing the lease clears it.
	RecoveryReason string `json:"recovery_reason,omitempty"`
}

func newLeaseID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generating lease identity: %w", err)
	}
	return hex.EncodeToString(id[:]), nil
}

type State struct {
	Version   int             `json:"version,omitempty"`
	Worktrees []WorktreeEntry `json:"worktrees"`
}

const stateVersion = 4

func stateFilePath(poolDir string) string {
	return filepath.Join(poolDir, "treehouse-state.json")
}

func stateKeyPath(poolDir string) string {
	return filepath.Join(poolDir, "treehouse-state.key")
}

// IsPoolDir reports whether dir is a managed pool directory (it holds a
// treehouse state file). It lets callers resolve a pool from a path without
// knowing treehouse's internal state-file layout.
func IsPoolDir(dir string) bool {
	_, err := os.Stat(stateFilePath(dir))
	return err == nil
}

func lockFilePath(poolDir string) string {
	return filepath.Join(poolDir, "treehouse-state.lock")
}

// ReadState loads the pool state file. A missing file is a fresh, empty pool
// unless worktree directories already exist and must be recovered.
// A file that exists but fails to parse - most likely a state file truncated
// by a crash mid-write - is NOT a hard failure: it would otherwise brick every
// pool command. Instead ReadState logs a loud warning and reconstructs a
// conservative state from the worktree directories still present on disk (see
// recoverCorruptState), so on-disk worktrees are never silently handed out,
// pruned, or destroyed while their real reservation state is unknown. If that
// scan cannot complete, ReadState fails closed rather than returning an
// incomplete state.
func ReadState(poolDir string) (State, error) {
	data, err := os.ReadFile(stateFilePath(poolDir))
	if err != nil {
		if os.IsNotExist(err) {
			if _, statErr := os.Stat(poolDir); os.IsNotExist(statErr) {
				return State{}, nil
			} else if statErr != nil {
				return State{}, statErr
			}
			return recoverMissingStateEntries(poolDir, State{})
		}
		return State{}, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return recoverCorruptState(poolDir, err)
	}
	if s.Version < 0 || s.Version > stateVersion {
		return State{}, fmt.Errorf("unsupported treehouse state version %d", s.Version)
	}
	key, keyErr := readStateKey(poolDir)
	// Unversioned state was written by a pre-3.0 release, none of which seeded
	// ignored files. That holds even beside a key: a 2.x binary still running
	// across the upgrade rewrites 3.0 state unversioned and drops any seed
	// inventory, which is adopted as empty rather than quarantining the pool.
	legacy := s.Version == 0 && (keyErr == nil || errors.Is(keyErr, fs.ErrNotExist))
	for i := range s.Worktrees {
		wt := &s.Worktrees[i]
		if legacy && !hasSeedState(*wt) {
			setSeedInventory(wt, nil, true)
			continue
		}
		if s.Version != stateVersion || keyErr != nil || !validSeedInventoryDigest(key, *wt) {
			wt.Leased = true
			// An interrupted acquisition has a known cause and must not be
			// mistaken for lost state or automatically released during recovery.
			if wt.Request == nil && wt.LeaseHolder != acquisitionIncompleteLeaseHolder {
				wt.LeaseHolder = RecoveredLeaseHolder
			}
			wt.SeededPaths = nil
			wt.SeedInventoryKnown = false
			wt.SeedInventoryDigest = ""
			wt.SeedBackend = ""
			wt.SeedAuthIdentity = ""
			if wt.LeasedAt.IsZero() {
				wt.LeasedAt = time.Now()
			}
		}
	}
	s.Version = stateVersion
	return recoverMissingStateEntries(poolDir, collapseAliasedEntries(s, os.Stat))
}

// collapseAliasedEntries merges entries that record one directory under two
// spellings. Releases before the identity-aware recovery scan registered a slot
// again when the pool was reached through another root (a symlink or a second
// mount of the same filesystem), so one directory could carry a leased entry and
// a free twin that Acquire would hand out. Aliases share the slot name, so only
// entries whose names repeat are statted. The entry kept is the most protective
// one (see aliasRank); its own path spelling and reservation are preserved.
// A reservation is cleared only explicitly, so every member holding one (an
// ordinary lease or a live owner) is kept: twins reserved by two sessions stay
// separate until each holder releases its own, and an interrupted acquisition
// stays quarantined until it is returned by name.
func collapseAliasedEntries(s State, stat func(string) (os.FileInfo, error)) State {
	byName := make(map[string]int, len(s.Worktrees))
	for _, wt := range s.Worktrees {
		byName[wt.Name]++
	}
	type identified struct {
		index int
		info  os.FileInfo
	}
	var groups [][]identified
	for i, wt := range s.Worktrees {
		if byName[wt.Name] < 2 {
			continue
		}
		info, err := stat(wt.Path)
		if err != nil || !info.IsDir() {
			continue
		}
		placed := false
		for g := range groups {
			if os.SameFile(groups[g][0].info, info) {
				groups[g] = append(groups[g], identified{i, info})
				placed = true
				break
			}
		}
		if !placed {
			groups = append(groups, []identified{{i, info}})
		}
	}
	drop := make(map[int]bool)
	for _, group := range groups {
		if len(group) < 2 {
			continue
		}
		keep := group[0].index
		for _, member := range group[1:] {
			if aliasRank(s.Worktrees[member.index], s.Worktrees[keep]) {
				keep = member.index
			}
		}
		for _, member := range group {
			if member.index != keep && !holdsReservation(s.Worktrees[member.index]) {
				drop[member.index] = true
			}
		}
	}
	if len(drop) == 0 {
		return s
	}
	merged := s.Worktrees[:0:0]
	for i, wt := range s.Worktrees {
		if !drop[i] {
			merged = append(merged, wt)
		}
	}
	s.Worktrees = merged
	return s
}

// aliasRank reports whether a should be kept over b when both record the same
// directory: an in-progress destroy first, then an ordinary lease over a
// recovered one, any lease over a live owner reservation, any reservation over
// none, and finally the older entry, so a reservation is never dropped for an
// idle twin. An owner whose process is gone reserves nothing, as in healState.
func aliasRank(a, b WorktreeEntry) bool {
	score := func(wt WorktreeEntry) int {
		alive := ownerAlive(wt)
		switch {
		case wt.Destroying && alive:
			return 5
		case holdsOrdinaryLease(wt):
			return 4
		case wt.Leased:
			return 3
		case alive:
			return 2
		default:
			return 1
		}
	}
	if sa, sb := score(a), score(b); sa != sb {
		return sa > sb
	}
	return a.CreatedAt.Before(b.CreatedAt)
}

// holdsOrdinaryLease reports whether wt carries a lease only a return clears:
// a holder's own, or the quarantine of an interrupted or failed acquisition.
// A recovered lease is the one kind treehouse frees by itself.
func holdsOrdinaryLease(wt WorktreeEntry) bool {
	return wt.Leased && wt.LeaseHolder != RecoveredLeaseHolder
}

// holdsReservation reports whether wt is reserved until someone releases it
// explicitly: an ordinary lease, or a live `get` or destroy process.
func holdsReservation(wt WorktreeEntry) bool {
	return holdsOrdinaryLease(wt) || ownerAlive(wt)
}

func hasSeedState(wt WorktreeEntry) bool {
	return wt.SeedInventoryKnown || len(wt.SeededPaths) > 0 || wt.SeedInventoryDigest != "" || wt.SeedBackend != "" || wt.SeedAuthIdentity != ""
}

func validSeedInventoryDigest(key []byte, wt WorktreeEntry) bool {
	return wt.SeedInventoryKnown && validSeedInventory(wt.SeededPaths) && validSeedMetadata(wt) && hmac.Equal([]byte(wt.SeedInventoryDigest), []byte(seedInventoryDigest(key, wt)))
}

func setSeedInventory(wt *WorktreeEntry, paths []string, known bool) {
	wt.SeededPaths = paths
	wt.SeedInventoryKnown = known
	wt.SeedInventoryDigest = ""
	wt.SeedBackend = ""
	wt.SeedAuthIdentity = ""
}

func seedInventoryDigest(key []byte, wt WorktreeEntry) string {
	if len(wt.SeededPaths) == 0 {
		wt.SeededPaths = []string{}
	}
	data, _ := json.Marshal(struct {
		Name        string   `json:"name"`
		Path        string   `json:"path"`
		SeededPaths []string `json:"seeded_paths"`
		SeedBackend string   `json:"seed_backend"`
		SeedAuthID  string   `json:"seed_auth_identity"`
	}{wt.Name, filepath.Clean(wt.Path), wt.SeededPaths, wt.SeedBackend, wt.SeedAuthIdentity})
	digest := hmac.New(sha256.New, key)
	_, _ = digest.Write(data)
	return hex.EncodeToString(digest.Sum(nil))
}

func readStateKey(poolDir string) ([]byte, error) {
	key, err := os.ReadFile(stateKeyPath(poolDir))
	if err != nil {
		return nil, err
	}
	if len(key) != sha256.Size {
		return nil, fmt.Errorf("invalid treehouse state key")
	}
	return key, nil
}

func ensureStateKey(poolDir string) ([]byte, error) {
	key, err := readStateKey(poolDir)
	if err == nil {
		return key, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	key = make([]byte, sha256.Size)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(stateKeyPath(poolDir), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if os.IsExist(err) {
		return readStateKey(poolDir)
	}
	if err != nil {
		return nil, err
	}
	if _, err := file.Write(key); err != nil {
		file.Close()
		return nil, err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	return key, nil
}

func prepareStateForWrite(poolDir string, s State) (State, error) {
	key, err := ensureStateKey(poolDir)
	if err != nil {
		for i := range s.Worktrees {
			if s.Worktrees[i].SeedInventoryKnown {
				return State{}, err
			}
		}
		key = make([]byte, sha256.Size)
		if _, err := rand.Read(key); err != nil {
			return State{}, err
		}
		if err := atomicWriteFile(stateKeyPath(poolDir), key, 0o600); err != nil {
			return State{}, err
		}
	}
	for i := range s.Worktrees {
		wt := &s.Worktrees[i]
		if wt.SeedInventoryKnown {
			if !validSeedInventory(wt.SeededPaths) {
				return State{}, fmt.Errorf("invalid seeded path inventory")
			}
			if len(wt.SeededPaths) > 0 && wt.SeedBackend == "" {
				wt.SeedBackend = vcs.WorktreeBackendName(wt.Path)
				if wt.SeedBackend == "jj" {
					wt.SeedAuthIdentity, err = vcs.JJSeedAuthenticationIdentity(wt.Path)
					if err != nil {
						return State{}, err
					}
				}
			}
			if !validSeedMetadata(*wt) {
				return State{}, fmt.Errorf("invalid seeded authentication metadata")
			}
			wt.SeedInventoryDigest = seedInventoryDigest(key, *wt)
		} else {
			wt.SeedInventoryDigest = ""
		}
	}
	s.Version = stateVersion
	return s, nil
}

func validSeedMetadata(wt WorktreeEntry) bool {
	if len(wt.SeededPaths) == 0 {
		return wt.SeedBackend == "" && wt.SeedAuthIdentity == ""
	}
	return (wt.SeedBackend == "git" && wt.SeedAuthIdentity == "") || (wt.SeedBackend == "jj" && wt.SeedAuthIdentity != "")
}

func validSeedInventory(paths []string) bool {
	for _, name := range paths {
		if name == "" || path.IsAbs(name) || path.Clean(name) != name || strings.ContainsAny(name, "\\\x00") {
			return false
		}
		first := strings.SplitN(name, "/", 2)[0]
		if strings.EqualFold(first, ".git") || strings.EqualFold(first, ".jj") {
			return false
		}
	}
	return true
}

// recoverMissingStateEntries quarantines on-disk worktrees omitted from an
// otherwise-valid state file. Their reservation and seed inventory are unknown,
// so they must remain unavailable until recovery proves them safe or they are
// explicitly returned.
func recoverMissingStateEntries(poolDir string, s State) (State, error) {
	return recoverMissingStateEntriesWithStat(poolDir, s, os.Stat)
}

func recoverMissingStateEntriesWithStat(poolDir string, s State, stat func(string) (os.FileInfo, error)) (State, error) {
	known := make(map[string]bool, len(s.Worktrees))
	for _, wt := range s.Worktrees {
		known[filepath.Clean(wt.Path)] = true
	}
	var identities []os.FileInfo
	identitiesLoaded := false

	slots, err := os.ReadDir(poolDir)
	if err != nil {
		return State{}, err
	}
	for _, slot := range slots {
		if !slot.IsDir() {
			continue
		}
		slotDir := filepath.Join(poolDir, slot.Name())
		nested, err := os.ReadDir(slotDir)
		if err != nil {
			return State{}, fmt.Errorf("scanning pool slot %s: %w", slotDir, err)
		}
		for _, entry := range nested {
			if !entry.IsDir() {
				continue
			}
			wtPath := filepath.Join(slotDir, entry.Name())
			if known[filepath.Clean(wtPath)] {
				continue
			}
			knownDirectory := false
			info, statErr := stat(wtPath)
			if statErr == nil && info.IsDir() {
				// Exact-path scans need no stats. On the first unknown spelling,
				// read each recorded identity once and reuse it for this scan.
				if !identitiesLoaded {
					for _, wt := range s.Worktrees {
						if other, err := stat(wt.Path); err == nil && other.IsDir() {
							identities = append(identities, other)
						}
					}
					identitiesLoaded = true
				}
				for _, other := range identities {
					if os.SameFile(info, other) {
						knownDirectory = true
						break
					}
				}
			}
			if knownDirectory {
				continue
			}
			if wt, ok := recoverOneWorktree(slot.Name(), wtPath); ok {
				s.Worktrees = append(s.Worktrees, wt)
				known[filepath.Clean(wtPath)] = true
				if identitiesLoaded && statErr == nil && info.IsDir() {
					identities = append(identities, info)
				}
			}
		}
	}
	return s, nil
}

// findWorktreeByPath preserves the recorded spelling and reservation when a
// caller reaches the same directory through another pool-root spelling.
// Exact matches also work for missing or damaged entries; aliases match only
// when both paths can be proven to identify the same directory.
func findWorktreeByPath(state *State, path string) *WorktreeEntry {
	for i := range state.Worktrees {
		if state.Worktrees[i].Path == path {
			return &state.Worktrees[i]
		}
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return nil
	}
	for i := range state.Worktrees {
		other, err := os.Stat(state.Worktrees[i].Path)
		if err == nil && other.IsDir() && os.SameFile(info, other) {
			return &state.Worktrees[i]
		}
	}
	return nil
}

// RecoveredLeaseHolder marks a WorktreeEntry whose reservation and seed
// inventory could not be trusted: one reconstructed by either recovery scan
// (recoverMissingStateEntries or recoverCorruptState), or one ReadState
// could not authenticate without an explicit incomplete-acquisition reservation.
// treehouse 3.0.0
// also put it on every entry of valid pre-3.0 state. None of these can be told
// apart, so all stay leased until recoverQuarantinedEntries proves one safe or
// a `return` naming the slot releases it; bulk `return --all` leaves them alone.
const RecoveredLeaseHolder = "recovered: state file was corrupt or truncated; verify before reuse"

// quarantineEntry builds the conservative entry both recovery scans write for a
// worktree whose reservation state was lost. It is leased under
// RecoveredLeaseHolder, so Acquire and prune skip it and destroy removes it only
// via an explicit single-target --include-leased. recoveryError is empty for a
// worktree whose marker resolved normally, and non-empty for one whose marker
// exists but could not be read.
func quarantineEntry(slotName, wtPath, recoveryError string) WorktreeEntry {
	now := time.Now()
	return WorktreeEntry{
		Name:          slotName,
		Path:          wtPath,
		CreatedAt:     now,
		Leased:        true,
		LeaseHolder:   RecoveredLeaseHolder,
		LeasedAt:      now,
		RecoveryError: recoveryError,
	}
}

// recoverOneWorktree resolves one on-disk worktree directory into a
// conservative quarantine entry, or reports that the directory is not a
// worktree at all. It is the single place both recovery scans decide what an
// unreadable marker means, so the two paths can never again treat the same
// condition differently - the asymmetry Greptile flagged was exactly that.
//
// Three outcomes:
//   - no VCS marker at all: not a pooled worktree; skip it (ok == false).
//   - marker readable ("git"/"jj"): recovered as a leased, quarantined entry.
//   - marker present but unreadable (a dangling or self-referential symlink, a
//     permission or loop error): recovered too, as a leased entry carrying the
//     read error. It stays unusable - Acquire and prune skip it exactly like
//     every other recovered entry - but visible: List reports it damaged with
//     the recorded reason, and a warning is printed so the failure is not
//     silent.
//
// Only an os.ReadDir failure is fatal, and that stays in the callers: it means
// the pool (or a slot) directory cannot be scanned at all, so there is no entry
// to recover and no way to know which healthy slots exist. A single unreadable
// marker is a per-slot problem and must not hide the healthy slots around it,
// which is why it is recovered here rather than surfaced as an error.
func recoverOneWorktree(slotName, wtPath string) (WorktreeEntry, bool) {
	flavor, err := vcs.WorktreeBackendNameChecked(wtPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "treehouse: WARNING: cannot read the VCS marker for %s (%v); recovered as leased and reported damaged - see `treehouse status`\n", wtPath, err)
		return quarantineEntry(slotName, wtPath, err.Error()), true
	}
	if flavor == "" {
		return WorktreeEntry{}, false
	}
	return quarantineEntry(slotName, wtPath, ""), true
}

// recoverCorruptState rebuilds a State from the worktree directories that exist
// under poolDir when the on-disk state file could not be parsed. The original
// state - including who owned or leased each worktree - is gone, so on-disk
// evidence alone cannot tell an idle spare from a live, process-independent
// lease. Every recovered entry is therefore marked leased: Acquire and prune
// skip it, and destroy only removes it via an explicit, single-target
// --include-leased. Only automatic recovery of a proven-safe slot or a return
// naming the slot clears the lease; recovery lost the trusted inventory of
// ignored files seeded into the worktree, so those files are not cleaned up.
func recoverCorruptState(poolDir string, parseErr error) (State, error) {
	slots, err := os.ReadDir(poolDir)
	if err != nil {
		return State{}, fmt.Errorf("state file %s is corrupt or truncated (%v), and recovery could not scan pool directory: %w", stateFilePath(poolDir), parseErr, err)
	}

	var recovered []WorktreeEntry
	for _, slot := range slots {
		if !slot.IsDir() {
			continue
		}
		slotDir := filepath.Join(poolDir, slot.Name())
		nested, err := os.ReadDir(slotDir)
		if err != nil {
			return State{}, fmt.Errorf("state file %s is corrupt or truncated (%v), and recovery could not scan %s: %w", stateFilePath(poolDir), parseErr, slotDir, err)
		}
		for _, n := range nested {
			if !n.IsDir() {
				continue
			}
			wtPath := filepath.Join(slotDir, n.Name())
			if wt, ok := recoverOneWorktree(slot.Name(), wtPath); ok {
				recovered = append(recovered, wt)
			}
		}
	}
	fmt.Fprintf(os.Stderr, "treehouse: WARNING: state file %s is corrupt or truncated (%v); recovering worktrees found on disk as leased because their seeded-file inventory is unknown. See `treehouse status` for automatic recovery results and any slots that still need inspection.\n", stateFilePath(poolDir), parseErr)
	return State{Worktrees: recovered}, nil
}

// WriteState persists the pool state file atomically: it writes to a temp file
// in the same directory, fsyncs it, commits it with the platform's replacement
// primitive, and syncs the parent directory where the platform supports that.
func WriteState(poolDir string, s State) error {
	s, err := prepareStateForWrite(poolDir, s)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(stateFilePath(poolDir), data, 0644)
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) (err error) {
	dir := filepath.Dir(path)
	fileMode, targetExists, err := replacementFileMode(path, perm)
	if err != nil {
		return err
	}

	tmp, tmpPath, err := createTempStateFile(dir, filepath.Base(path), fileMode)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(tmpPath)
		}
	}()

	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if targetExists {
		if err = tmp.Chmod(fileMode); err != nil {
			tmp.Close()
			return err
		}
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = commitStateFile(tmpPath, path, targetExists); err != nil {
		return err
	}
	return nil
}

func replacementFileMode(path string, perm os.FileMode) (os.FileMode, bool, error) {
	info, err := os.Stat(path)
	if err == nil {
		return info.Mode().Perm(), true, nil
	}
	if os.IsNotExist(err) {
		return perm.Perm(), false, nil
	}
	return 0, false, err
}

func createTempStateFile(dir, base string, perm os.FileMode) (*os.File, string, error) {
	for range 100 {
		var suffix [8]byte
		if _, err := rand.Read(suffix[:]); err != nil {
			return nil, "", err
		}
		path := filepath.Join(dir, fmt.Sprintf("%s.tmp-%x", base, suffix))
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, perm)
		if err == nil {
			return f, path, nil
		}
		if os.IsExist(err) {
			continue
		}
		return nil, "", err
	}
	return nil, "", fmt.Errorf("creating temporary state file: too many name collisions")
}

func WithStateLock(poolDir string, fn func() error) error {
	return withPoolLock(poolDir, func() error {
		if err := recoverQuarantinedEntries(poolDir); err != nil {
			return err
		}
		return fn()
	})
}

// A request lookup must see lost or corrupt state before automatic recovery
// can discard its only evidence of an unmatched acquisition.
func withPoolLock(poolDir string, fn func() error) error {
	if err := os.MkdirAll(poolDir, 0755); err != nil {
		return err
	}

	lockPath := lockFilePath(poolDir)
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	if err := lockFile(f); err != nil {
		return err
	}
	defer unlockFile(f)

	return fn()
}
