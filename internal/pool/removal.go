package pool

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// pruneSkipRemovalBlocked groups slots whose tree contains a directory the
// current user could not empty, so removal would fail partway through.
const pruneSkipRemovalBlocked = "removal blocked"

// removalBlockedError reports a directory that would make deleting a slot fail
// partway: git deregisters the worktree first, so a deletion that then cannot
// finish leaves a damaged slot behind. Path is relative to the worktree, or
// absolute for a directory outside it. Err is the underlying filesystem error,
// if any, kept for verbose output.
type removalBlockedError struct {
	Path   string
	Reason string
	Err    error
}

func (e *removalBlockedError) Error() string {
	return fmt.Sprintf("%s: %s", e.Reason, e.Path)
}

// inspectRemovalTree is the one walk behind prune's size accounting and its
// removability preflight. It runs during planning, before anything is
// deregistered or deleted, so the dry run predicts the same skip --yes makes.
//
// The walk never follows symlinks (filepath.WalkDir lstats every entry), so a
// link pointing outside the slot is neither measured nor judged. It fails
// closed: a directory that cannot be inspected, lacks owner write or search
// permission, or belongs to another user returns *removalBlockedError. Any other
// failure is returned as an ordinary error. Deleting root unlinks it from its
// parent, so the parent, without walking its other contents, must grant the
// current user effective write and search access; owning it is not required
// (a shared sticky directory such as /tmp qualifies, because the walk already
// proved the user owns root). It is a preflight, not a lock: it cannot see
// permission changes made after it ran, which is why execution repeats the
// planning check before it deletes.
//
// root is the directory that will be deleted; display is the directory paths in
// the error are made relative to (the worktree). Entries outside it, including
// root itself when it is the worktree's parent and root's parent, are named by
// absolute path.
func inspectRemovalTree(root, display string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return err
			}
			return &removalBlockedError{Path: removalDisplayPath(display, path), Reason: "cannot inspect directory", Err: err}
		}
		info, err := entry.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return err
			}
			return &removalBlockedError{Path: removalDisplayPath(display, path), Reason: "cannot inspect", Err: err}
		}
		total += info.Size()
		if !entry.IsDir() {
			return nil
		}
		if reason := removalDirectoryBlocked(info); reason != "" {
			return &removalBlockedError{Path: removalDisplayPath(display, path), Reason: reason}
		}
		return nil
	})
	if err != nil {
		return total, err
	}
	parent := filepath.Dir(root)
	if _, err := os.Stat(parent); err != nil {
		return total, &removalBlockedError{Path: parent, Reason: "cannot inspect directory", Err: err}
	}
	if err := removalParentAccess(parent); err != nil {
		return total, &removalBlockedError{Path: parent, Reason: "directory without write or search access", Err: err}
	}
	return total, nil
}

// removalDisplayPath names path relative to the worktree, or by absolute path
// for the rare entry outside it, so a short relative spelling always means a
// directory inside the worktree.
func removalDisplayPath(display, path string) string {
	rel, err := filepath.Rel(display, path)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return rel
	}
	return path
}

// removalSkipFromError turns an inspectRemovalTree failure into a skip entry.
// A blocked tree is reported as "removal blocked"; any other failure keeps the
// existing cannot-measure classification.
func removalSkipFromError(name, path string, err error) PruneSkipped {
	var blocked *removalBlockedError
	if errors.As(err, &blocked) {
		detail := ""
		if blocked.Err != nil {
			detail = blocked.Err.Error()
		}
		return newPruneSkipped(name, path, pruneSkipRemovalBlocked, blocked.Error(), detail)
	}
	return newPruneSkipped(name, path, pruneSkipCannotMeasureSize, "cannot measure size", err.Error())
}
