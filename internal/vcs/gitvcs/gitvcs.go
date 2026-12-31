package gitvcs

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// FindMainRepoRoot returns the main repository root for the current working
// directory. Inside a linked worktree it resolves back to the owning
// repository, so pool resolution is stable no matter where a command runs.
func FindMainRepoRoot() (string, error) {
	return FindMainRepoRootFrom("")
}

func FindRepoRoot() (string, error) {
	return runGit("", "rev-parse", "--show-toplevel")
}

func FindRepoRootFrom(dir string) (string, error) {
	return runGit(dir, "rev-parse", "--show-toplevel")
}

// FindMainRepoRootFrom returns the main repository root for dir.
// For linked worktrees, it resolves the worktree root back to the owning
// repository.
func FindMainRepoRootFrom(dir string) (string, error) {
	repoRoot, err := FindRepoRootFrom(dir)
	if err != nil {
		return "", err
	}
	return mainRepoRoot(repoRoot), nil
}

func GetDefaultBranch(repoRoot string) (string, error) {
	mainRoot := mainRepoRoot(repoRoot)

	// Try remote HEAD first (most reliable when remote exists).
	if HasRemote(mainRoot, "origin") {
		if out, err := runGit(mainRoot, "symbolic-ref", "refs/remotes/origin/HEAD"); err == nil {
			if branch, ok := strings.CutPrefix(out, "refs/remotes/origin/"); ok && branch != "" {
				return branch, nil
			}
		}
	}

	return getLocalDefaultBranch(mainRoot)
}

func mainRepoRoot(repoRoot string) string {
	mainRoot := repoRoot
	if dir, err := runGit(repoRoot, "rev-parse", "--git-common-dir"); err == nil {
		if d, err2 := runGit(repoRoot, "rev-parse", "--path-format=absolute", "--git-common-dir"); err2 == nil {
			dir = d
		}
		if root, ok := repoRootFromCommonGitDir(dir); ok {
			mainRoot = root
		}
	}
	return mainRoot
}

// CommonGitDir returns the absolute path to the repository's common git
// directory for the repo containing dir. For a linked worktree this is the
// shared .git of the main repository, so files such as info/exclude resolve to
// the single shared location git actually reads.
func CommonGitDir(dir string) (string, error) {
	out, err := runGit(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		// Older git without --path-format falls back to a possibly-relative path.
		out, err = runGit(dir, "rev-parse", "--git-common-dir")
		if err != nil {
			return "", err
		}
	}
	p := filepath.Clean(filepath.FromSlash(out))
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	return p, nil
}

func repoRootFromCommonGitDir(dir string) (string, bool) {
	cleaned := filepath.Clean(filepath.FromSlash(dir))
	if filepath.Base(cleaned) != ".git" {
		return "", false
	}
	return filepath.Dir(cleaned), true
}

func getLocalDefaultBranch(mainRoot string) (string, error) {
	if out, err := runGit(mainRoot, "symbolic-ref", "HEAD"); err == nil {
		if branch, ok := strings.CutPrefix(out, "refs/heads/"); ok && branch != "" {
			return branch, nil
		}
	}

	if out, err := runGit(mainRoot, "config", "init.defaultBranch"); err == nil && out != "" {
		return out, nil
	}

	return "", fmt.Errorf("cannot determine default branch: try running 'git fetch' or ensure you are on a branch")
}

func HasRemote(repoRoot, name string) bool {
	out, err := runGit(repoRoot, "remote")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == name {
			return true
		}
	}
	return false
}

func GetRemoteURL(repoRoot string) (string, error) {
	return runGit(repoRoot, "remote", "get-url", "origin")
}

func refExists(repoRoot, ref string) bool {
	_, err := runGit(repoRoot, "rev-parse", "--verify", ref)
	return err == nil
}

// branchRef returns whichever of the local branch or remote-tracking branch is
// further ahead. If they have diverged (neither is an ancestor of the other),
// it prefers origin. Falls back to whichever ref exists.
//
// Both are returned fully qualified. A bare branch name would let git's
// disambiguation pick refs/tags/<name>, which it ranks above refs/heads/<name>,
// and silently cut the worktree from a same-named tag.
func branchRef(repoRoot, branch string) string {
	local := "refs/heads/" + branch
	remote := remoteTrackingRef("origin", branch)
	hasLocal := refExists(repoRoot, local)
	hasRemote := refExists(repoRoot, remote)

	switch {
	case hasLocal && hasRemote:
		// If local is ancestor of remote, remote is ahead (or equal).
		if isAncestor(repoRoot, local, remote) {
			return remote
		}
		// Otherwise local is ahead or they diverged; prefer local when
		// it's strictly ahead, prefer remote on divergence.
		if isAncestor(repoRoot, remote, local) {
			return local
		}
		return remote
	case hasLocal:
		return local
	default:
		return remote
	}
}

// CheckedOutBranch reports the branch a worktree currently has checked out.
// A detached HEAD returns an empty string with no error: that is the honest
// answer, and `git describe`-style guessing would name a tag or a commit that
// no later checkout can be resumed from. A genuine read failure - the path is
// not a repository, its .git pointer is broken, permissions deny the read -
// returns an error instead of masquerading as a detached HEAD, so callers can
// tell the two apart.
func CheckedOutBranch(worktreePath string) (string, error) {
	cmd := exec.Command("git", "symbolic-ref", "-q", "--short", "HEAD")
	cmd.Dir = worktreePath
	out, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(out)), nil
	}
	// With --quiet, a detached HEAD (a direct commit rather than a symbolic
	// ref) exits 1 and prints nothing: that is the report, not a failure.
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
		return "", nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return "", fmt.Errorf("git symbolic-ref -q --short HEAD: %s", strings.TrimSpace(string(exitErr.Stderr)))
	}
	return "", err
}

// BranchExists reports whether branch names refs/heads/<branch> or
// refs/remotes/origin/<branch>, the two refs branchRef chooses between.
//
// It looks the refs up EXACTLY rather than through rev-parse --verify, which
// resolves revision expressions: refs/heads/<b>^, ~3 and @{0} all verify under
// rev-parse, so the prefixes alone would accept a pinned commit as a base and
// persist the expression as the slot's recorded base. HEAD is rejected by name
// because git clone writes refs/remotes/origin/HEAD. An unreadable repository
// reports every branch as missing, which fails closed.
func BranchExists(repoRoot, branch string) bool {
	if branch == "" || branch == "HEAD" {
		return false
	}
	return exactRefExists(repoRoot, "refs/heads/"+branch) ||
		exactRefExists(repoRoot, remoteTrackingRef("origin", branch))
}

func exactRefExists(repoRoot, ref string) bool {
	_, err := runGit(repoRoot, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// BranchMergeRef returns the fully qualified ref merge-safety checks should
// compare against for branch, or "" when branch names no local or
// remote-tracking branch.
func BranchMergeRef(repoRoot, branch string) string {
	if !BranchExists(repoRoot, branch) {
		return ""
	}
	return branchRef(repoRoot, branch)
}

func remoteTrackingRef(remote, branch string) string {
	return "refs/remotes/" + remote + "/" + branch
}

// isAncestor returns true if ref a is an ancestor of (or equal to) ref b.
func isAncestor(repoRoot, a, b string) bool {
	_, err := runGit(repoRoot, "merge-base", "--is-ancestor", a, b)
	return err == nil
}

// AddWorktree creates a detached worktree at path. --force clears a stale
// registration for this exact path, left behind by a crashed or forcibly
// removed worktree, which git otherwise rejects as "missing but already
// registered". It never touches another path's registration: a repository-wide
// `git worktree prune` would, and git cannot tell a deleted worktree from one
// it cannot stat (another account's private pool root), so it would
// deregister that live slot and hand its registration name to this one. With
// --detach no branch checkout rule applies, and git still refuses a non-empty
// path or a locked registration.
func AddWorktree(repoRoot, path, branch string) error {
	return AddWorktreeAtCommit(repoRoot, path, branchRef(repoRoot, branch))
}

// AddWorktreeAtCommit is AddWorktree for an already resolved commit or ref.
func AddWorktreeAtCommit(repoRoot, path, commit string) error {
	_, err := runGit(repoRoot, "worktree", "add", "--force", "--detach", path, commit)
	return err
}

// AddUnregisteredWorktree adds a detached worktree at commit. Unlike
// AddWorktree it lets git refuse a path that is still registered: the missing
// directory may have been moved away with its files.
func AddUnregisteredWorktree(repoRoot, path, commit string) error {
	_, err := runGit(repoRoot, "worktree", "add", "--detach", path, commit)
	return err
}

func BranchCommit(repoRoot, branch string) (string, error) {
	return runGit(repoRoot, "rev-parse", "--verify", branchRef(repoRoot, branch)+"^{commit}")
}

func WorktreeAtCommit(worktreePath, commit string) (bool, error) {
	head, err := worktreeHead(worktreePath)
	if err != nil {
		return false, err
	}
	branch, err := CheckedOutBranch(worktreePath)
	return err == nil && branch == "" && head == commit, err
}

func ValidateBranchName(repoRoot, branch string) error {
	name, err := runGit(repoRoot, "check-ref-format", "--branch", branch)
	if err != nil {
		return err
	}
	if name != branch {
		return fmt.Errorf("branch name %q expands to %q", branch, name)
	}
	return nil
}

func LocalBranchExists(repoRoot, branch string) (bool, error) {
	cmd := exec.Command("git", "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	cmd.Dir = repoRoot
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// ErrBranchCreated marks checkout failures after this invocation created the
// branch. The worktree may contain hook output and must not be force-removed.
var ErrBranchCreated = errors.New("branch created before checkout failed")

// CreateBranch creates and checks out branch at the worktree's current HEAD.
func CreateBranch(worktreePath, branch string) error {
	return createBranch(worktreePath, branch, func(dir string, args ...string) (string, error) {
		if args[0] == "checkout" {
			cmd := exec.Command("git", args...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				return strings.TrimSpace(string(out)), fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
			}
			return strings.TrimSpace(string(out)), nil
		}
		return runGit(dir, args...)
	})
}

func createBranch(worktreePath, branch string, run func(string, ...string) (string, error)) error {
	// A successful `git branch` proves this invocation created the ref: Git
	// refuses an existing name, including one created concurrently.
	expectedHead, err := run(worktreePath, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return err
	}
	if _, err := run(worktreePath, "branch", "--", branch, expectedHead); err != nil {
		return err
	}
	checkoutOutput, checkoutErr := run(worktreePath, "checkout", branch)
	if checkoutErr != nil && checkoutOutput != "" {
		checkoutErr = fmt.Errorf("%w\n%s", checkoutErr, checkoutOutput)
	}
	// Exit status alone is not authoritative: a post-checkout hook can fail
	// after checkout or succeed after switching HEAD to another branch.
	// Both the symbolic branch and commit must still match the acquisition.
	// A hook can advance the branch without changing its name.
	checkedOut, checkedOutErr := run(worktreePath, "symbolic-ref", "-q", "--short", "HEAD")
	head, headErr := run(worktreePath, "rev-parse", "--verify", "HEAD^{commit}")
	if checkedOutErr == nil && checkedOut == branch && headErr == nil && head == expectedHead {
		if checkoutErr != nil {
			fmt.Fprintf(os.Stderr, "warning: checkout of branch %q completed despite an error: %v\n", branch, checkoutErr)
		}
		return nil
	}
	if checkoutErr == nil {
		checkoutErr = fmt.Errorf("checkout of branch %q did not leave HEAD on that branch at commit %s", branch, expectedHead)
		if checkoutOutput != "" {
			checkoutErr = fmt.Errorf("%w\n%s", checkoutErr, checkoutOutput)
		}
	}
	return fmt.Errorf("%w: %w (branch %q was created and left in place for manual inspection/removal)", ErrBranchCreated, checkoutErr, branch)
}

// SeedWorktree copies ignored files selected by manifest, or by the committed
// .worktreeinclude at the destination HEAD when manifest is nil.
func SeedWorktree(repoRoot, worktreePath string, manifest []byte) error {
	_, err := SeedWorktreeWithInventory(repoRoot, worktreePath, manifest)
	return err
}

// SeedWorktreeWithInventory returns the paths it copied so the pool can remove
// them later without trusting mutable content in the acquired worktree.
func SeedWorktreeWithInventory(repoRoot, worktreePath string, manifest []byte) ([]string, error) {
	return seedWorktreeWithInventory(repoRoot, worktreePath, nil, nil, "", manifest, false)
}

// SeedWorktreeKeepingFiles is SeedWorktreeWithInventory, except that it accepts
// an existing file with the same content and refuses to replace any other.
func SeedWorktreeKeepingFiles(repoRoot, worktreePath string, manifest []byte) ([]string, error) {
	return seedWorktreeWithInventory(repoRoot, worktreePath, nil, nil, "", manifest, true)
}

func SeedWorktreeWithInventoryFromGitStore(repoRoot, worktreePath, gitDir, ref string, manifest []byte) ([]string, error) {
	env := append(os.Environ(), "GIT_DIR="+gitDir, "GIT_WORK_TREE="+repoRoot)
	trackedOutput, err := gitOutputEnv(repoRoot, env, nil, "ls-tree", "-rz", "--name-only", ref)
	if err != nil {
		return nil, err
	}
	if trackedOutput == nil {
		trackedOutput = []byte{}
	}
	return seedWorktreeWithInventory(repoRoot, worktreePath, env, trackedOutput, ref, manifest, false)
}

func seedWorktreeWithInventory(repoRoot, worktreePath string, gitEnv []string, trackedOutput []byte, manifestRef string, manifest []byte, keepFiles bool) ([]string, error) {
	selected, err := selectedSeedPathsEnv(repoRoot, worktreePath, gitEnv, manifestRef, manifest)
	if err != nil || len(selected) == 0 {
		return nil, err
	}

	// Source ignore rules do not authorize replacing paths tracked at the
	// destination, which may be checked out at a different commit.
	if trackedOutput == nil {
		trackedOutput, err = gitOutput(worktreePath, nil, "ls-files", "-z")
		if err != nil {
			return nil, err
		}
	}
	ignoreCase, err := worktreeCaseInsensitive(worktreePath)
	if err != nil {
		return nil, err
	}
	canonical := func(name string) string {
		if ignoreCase {
			return strings.ToLower(name)
		}
		return name
	}
	tracked := make(map[string]bool)
	for _, name := range bytes.Split(bytes.TrimSuffix(trackedOutput, []byte{0}), []byte{0}) {
		tracked[canonical(string(name))] = true
	}
	isTracked := func(name string) bool {
		name = canonical(name)
		for trackedName := range tracked {
			if strings.HasPrefix(trackedName, name+"/") {
				return true
			}
		}
		for {
			if tracked[name] {
				return true
			}
			separator := strings.LastIndexByte(name, '/')
			if separator < 0 {
				return false
			}
			name = name[:separator]
		}
	}
	var eligible bytes.Buffer
	for _, name := range bytes.Split(bytes.TrimSuffix(selected, []byte{0}), []byte{0}) {
		if !isTracked(string(name)) {
			eligible.Write(name)
			eligible.WriteByte(0)
		}
	}
	selected = eligible.Bytes()
	if len(selected) == 0 {
		return nil, nil
	}

	// Keep a no-follow handle open so a replaced root cannot inherit the expected identity.
	destination, err := openDirectoryNoFollow(worktreePath)
	if err != nil {
		return nil, err
	}
	defer destination.Close()
	expected, err := destination.Stat()
	if err != nil {
		return nil, err
	}
	if !expected.IsDir() || expected.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("refusing to seed symlinked worktree %s", worktreePath)
	}

	// Rooted operations reject paths that escape either checkout.
	sourceRoot, err := os.OpenRoot(repoRoot)
	if err != nil {
		return nil, err
	}
	defer sourceRoot.Close()

	destinationRoot, err := openRootUnchanged(worktreePath, expected)
	if err != nil {
		return nil, err
	}
	defer destinationRoot.Close()
	var copied []string
	failed := func(err error) ([]string, error) { return copied, err }
	for _, name := range bytes.Split(bytes.TrimSuffix(selected, []byte{0}), []byte{0}) {
		rel := filepath.FromSlash(string(name))
		info, err := sourceRoot.Lstat(rel)
		if err != nil {
			return failed(err)
		}

		var data []byte
		mode := info.Mode().Perm()
		switch {
		case info.Mode().IsRegular():
			data, err = sourceRoot.ReadFile(rel)
		case info.Mode()&os.ModeSymlink != 0:
			var target string
			target, err = sourceRoot.Readlink(rel)
			data = []byte(target)
			mode = 0o666
		default:
			continue
		}
		if err != nil {
			return failed(err)
		}

		// Copy through rooted filesystem operations rather than Git's index
		// machinery, which can execute repository-configured content filters.
		if err := ensureRootedDir(destinationRoot, filepath.Dir(rel)); err != nil {
			return failed(err)
		}
		dst, err := destinationRoot.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if keepFiles && errors.Is(err, fs.ErrExist) {
			info, err := destinationRoot.Lstat(rel)
			var existing []byte
			if err == nil && info.Mode().IsRegular() {
				existing, err = destinationRoot.ReadFile(rel)
			}
			if err != nil || !info.Mode().IsRegular() || !bytes.Equal(existing, data) {
				return failed(fmt.Errorf("refusing to replace existing seed destination %s", filepath.ToSlash(rel)))
			}
			copied = append(copied, filepath.ToSlash(rel))
			continue
		}
		if errors.Is(err, fs.ErrExist) {
			// A reused slot can hold an ignored file at a selected path that is
			// not in its seed inventory, for example one local tooling wrote.
			// Refresh it as a new slot would get it, and still create exclusively.
			if err = removeSeedDestination(destinationRoot, rel); err == nil {
				dst, err = destinationRoot.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
			}
		}
		if err != nil {
			return failed(err)
		}
		// Once created, the path belongs in cleanup even if writing or closing it fails.
		copied = append(copied, filepath.ToSlash(rel))
		if _, err := dst.Write(data); err != nil {
			dst.Close()
			return failed(err)
		}
		if err := dst.Chmod(mode); err != nil {
			dst.Close()
			return failed(err)
		}
		if err := dst.Close(); err != nil {
			return failed(err)
		}
	}
	return copied, nil
}

// removeSeedDestination removes an existing regular file at a selected seed
// path. Symlinks, directories, and special files are refused.
func removeSeedDestination(root *os.Root, name string) error {
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to replace existing seed destination %s", filepath.ToSlash(name))
	}
	return root.Remove(name)
}

func worktreeCaseInsensitive(worktreePath string) (bool, error) {
	markerName := ".git"
	marker, err := os.Stat(filepath.Join(worktreePath, markerName))
	if os.IsNotExist(err) {
		markerName = ".jj"
		marker, err = os.Stat(filepath.Join(worktreePath, markerName))
	}
	if err != nil {
		return false, err
	}
	// The filesystem, rather than a mutable Git setting, decides whether two
	// differently cased destination paths can refer to the same tracked file.
	alias, err := os.Stat(filepath.Join(worktreePath, strings.ToUpper(markerName)))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return os.SameFile(marker, alias), nil
}

const worktreeIncludeName = ".worktreeinclude"

func selectedSeedPathsEnv(repoRoot, worktreePath string, gitEnv []string, manifestRef string, manifest []byte) ([]byte, error) {
	// An explicitly empty override must not fall back to repository selections.
	if manifest == nil {
		var err error
		manifest, err = committedWorktreeInclude(repoRoot, worktreePath, gitEnv, manifestRef)
		if err != nil {
			return nil, err
		}
	}
	if len(manifest) == 0 {
		return nil, nil
	}
	return selectedSeedPathsWithManifestEnv(repoRoot, manifest, gitEnv)
}

// committedWorktreeInclude returns the blob of .worktreeinclude at the commit
// the destination worktree was cut from. A dirty or untracked working-tree
// file in repoRoot is never trusted: a missing committed file is a no-op.
func committedWorktreeInclude(repoRoot, worktreePath string, gitEnv []string, ref string) ([]byte, error) {
	dir := repoRoot
	if ref == "" {
		ref = "HEAD"
		if worktreePath != "" {
			dir = worktreePath
			gitEnv = nil
		}
	}
	listed, err := gitOutputEnv(dir, gitEnv, nil, "ls-tree", "-z", "--name-only", "--full-tree", ref, "--", worktreeIncludeName)
	if err != nil {
		return nil, err
	}
	found := false
	for _, name := range bytes.Split(bytes.TrimSuffix(listed, []byte{0}), []byte{0}) {
		if string(name) == worktreeIncludeName {
			found = true
			break
		}
	}
	if !found {
		return nil, nil
	}
	kind, err := gitOutputEnv(dir, gitEnv, nil, "cat-file", "-t", ref+":"+worktreeIncludeName)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(kind)) != "blob" {
		return nil, fmt.Errorf("committed %s is not a file", worktreeIncludeName)
	}
	return gitOutputEnv(dir, gitEnv, nil, "cat-file", "blob", ref+":"+worktreeIncludeName)
}

func selectedSeedPathsWithManifest(repoRoot string, manifest []byte) ([]byte, error) {
	return selectedSeedPathsWithManifestEnv(repoRoot, manifest, nil)
}

func selectedSeedPathsWithManifestEnv(repoRoot string, manifest []byte, gitEnv []string) ([]byte, error) {
	selected, err := manifestSelectedPathsEnv(repoRoot, manifest, gitEnv)
	if err != nil || len(selected) == 0 {
		return selected, err
	}
	ignored, err := gitOutputEnv(repoRoot, gitEnv, nil,
		"ls-files", "-z", "--others", "--ignored", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	ignoredPaths := make(map[string]bool)
	for _, name := range bytes.Split(bytes.TrimSuffix(ignored, []byte{0}), []byte{0}) {
		ignoredPaths[string(name)] = true
	}
	var eligible bytes.Buffer
	for _, name := range bytes.Split(bytes.TrimSuffix(selected, []byte{0}), []byte{0}) {
		if ignoredPaths[string(name)] {
			eligible.Write(name)
			eligible.WriteByte(0)
		}
	}
	return eligible.Bytes(), nil
}

func manifestSelectedPaths(repoRoot string, manifest []byte) ([]byte, error) {
	return manifestSelectedPathsEnv(repoRoot, manifest, nil)
}

func manifestSelectedPathsEnv(repoRoot string, manifest []byte, gitEnv []string) ([]byte, error) {
	excludeFile, err := os.CreateTemp("", "treehouse-worktreeinclude-")
	if err != nil {
		return nil, err
	}
	excludePath := excludeFile.Name()
	defer os.Remove(excludePath)
	if _, err := excludeFile.Write(manifest); err != nil {
		excludeFile.Close()
		return nil, err
	}
	if err := excludeFile.Close(); err != nil {
		return nil, err
	}

	// Git owns the pattern language so .worktreeinclude behaves exactly like
	// an exclude file, including negation, escaping, and ** patterns.
	return gitOutputEnv(repoRoot, gitEnv, nil,
		"ls-files", "-z", "--others", "--ignored", "--exclude-from="+excludePath)
}

func openRootUnchanged(path string, expected os.FileInfo) (*os.Root, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	reject := func() (*os.Root, error) {
		root.Close()
		return nil, fmt.Errorf("refusing to seed replaced worktree %s", path)
	}
	actual, err := root.Stat(".")
	if err != nil {
		root.Close()
		return nil, err
	}
	if !os.SameFile(expected, actual) {
		return reject()
	}

	// Re-open without following the final component so an alias to the same
	// directory cannot pass the identity check. The rooted handle remains safe
	// if the pathname changes after this validation.
	current, err := openDirectoryNoFollow(path)
	if err != nil {
		return reject()
	}
	defer current.Close()
	currentInfo, err := current.Stat()
	if err != nil || !currentInfo.IsDir() || !os.SameFile(actual, currentInfo) {
		return reject()
	}
	return root, nil
}

func ensureRootedDir(root *os.Root, name string) error {
	if name == "." {
		return nil
	}
	current := ""
	for _, part := range strings.Split(name, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := root.Lstat(current)
		if os.IsNotExist(err) {
			if err := root.Mkdir(current, 0o755); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if info.IsDir() {
			continue
		}
		return fmt.Errorf("refusing to replace existing seed ancestor %s", name)
	}
	return nil
}

func RemoveWorktree(repoRoot, path string) error {
	_, err := runGit(repoRoot, "worktree", "remove", "--force", path)
	return err
}

// RemoveCleanWorktree removes a clean git worktree without forcing deletion.
func RemoveCleanWorktree(repoRoot, path string) error {
	_, err := runGit(repoRoot, "worktree", "remove", path)
	return err
}

// HasUnseededBranchCreationOutput ignores checkout-hook uncertainty when no
// checkout ran, but inspects reference-transaction hooks and worktree output.
func HasUnseededBranchCreationOutput(worktreePath string, seededPaths []string) (bool, error) {
	// A configured hooks path can be relative to the invocation directory.
	hooksPath := exec.Command("git", "config", "--get", "core.hooksPath")
	hooksPath.Dir = worktreePath
	var configuredHooksPath string
	if out, err := hooksPath.Output(); err == nil {
		configuredHooksPath = strings.TrimSpace(string(out))
	} else if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		return true, err
	}
	var hook string
	if configuredHooksPath != "" {
		hook = filepath.Join(configuredHooksPath, "reference-transaction")
	} else {
		var err error
		hook, err = runGit(worktreePath, "rev-parse", "--git-path", "hooks/reference-transaction")
		if err != nil {
			return true, err
		}
	}
	if !filepath.IsAbs(hook) {
		hook = filepath.Join(worktreePath, hook)
	}
	if info, err := os.Stat(hook); err == nil {
		// Windows does not expose executable permission bits, but Git for
		// Windows still runs hook scripts found at this path.
		if info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0111 != 0) {
			return true, nil
		}
	} else if !os.IsNotExist(err) {
		return true, err
	}

	known := make(map[string]struct{}, len(seededPaths))
	for _, name := range seededPaths {
		known[name] = struct{}{}
	}
	for _, args := range [][]string{
		{"ls-files", "-z", "--others", "--exclude-standard"},
		{"ls-files", "-z", "--others", "--ignored", "--exclude-standard"},
	} {
		out, err := gitOutputEnv(worktreePath, nil, nil, args...)
		if err != nil {
			return true, err
		}
		for _, name := range bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0}) {
			if len(name) == 0 {
				continue
			}
			if _, ok := known[string(name)]; !ok {
				return true, nil
			}
		}
	}
	return IsDirty(worktreePath)
}

func Fetch(repoRoot string) error {
	if !HasRemote(repoRoot, "origin") {
		return nil
	}
	_, err := execGit(repoRoot, false, "fetch", "origin")
	return err
}

func ResetWorktree(worktreePath, branch string) error {
	return ResetWorktreeWithSeededPaths(worktreePath, branch, nil)
}

// ResetWorktreeWithSeededPaths resolves the branch once, records the current
// HEAD, then performs the same guarded reset used by pool reuse.
func ResetWorktreeWithSeededPaths(worktreePath, branch string, seededPaths []string) error {
	return resetWorktreeBranchWithSeededPaths(worktreePath, branch, seededPaths, false)
}

// ForceResetWorktreeWithSeededPaths performs ResetWorktreeWithSeededPaths and
// also removes untracked nested git repositories (git clean -ffd). Only
// explicit `return --force` callers should use this.
func ForceResetWorktreeWithSeededPaths(worktreePath, branch string, seededPaths []string) error {
	return resetWorktreeBranchWithSeededPaths(worktreePath, branch, seededPaths, true)
}

func resetWorktreeBranchWithSeededPaths(worktreePath, branch string, seededPaths []string, removeNestedRepos bool) error {
	ref, err := resolveResetRef(worktreePath, branch)
	if err != nil {
		return err
	}
	head, err := worktreeHead(worktreePath)
	if err != nil {
		return err
	}
	return resetWorktreeToRef(worktreePath, ref, head, false, seededPaths, true, removeNestedRepos, nil)
}

// ResetWorktreeToRef resets worktreePath to an already resolved commit.
// expectedHead is the worktree HEAD recorded at check time.
//
// The re-read and the destructive update run while holding git's own lock on
// HEAD. Concurrent git processes that would change HEAD (commit, checkout,
// merge, rebase) cannot take that lock, so they cannot sneak a new commit in
// after the comparison. When requireClean is set, dirtiness is re-checked
// under that lock before read-tree/clean, so uncommitted file or index changes
// that landed after the caller's dirty check are not overwritten. The worktree
// is updated with read-tree/clean, which do not need the lock; see lockHead
// for how HEAD itself is committed.
func ResetWorktreeToRef(worktreePath, ref, expectedHead string, requireClean bool) error {
	return resetWorktreeToRef(worktreePath, ref, expectedHead, requireClean, nil, false, false, nil)
}

// ResetWorktreeToRefWithSeededPaths removes the pool's trusted seed inventory
// before restoring tracked content. A nil inventory does not authorize any
// ignored-file deletion.
func ResetWorktreeToRefWithSeededPaths(worktreePath, ref, expectedHead string, requireClean bool, seededPaths []string) error {
	return resetWorktreeToRef(worktreePath, ref, expectedHead, requireClean, seededPaths, true, false, nil)
}

// resetWorktreeToRef runs verify, when non-nil, after HEAD is locked and
// compared and before anything is removed or rewritten.
func resetWorktreeToRef(worktreePath, ref, expectedHead string, requireClean bool, seededPaths []string, cleanSeeds, removeNestedRepos bool, verify func() error) error {
	if !isCommitID(expectedHead) || !isCommitID(ref) {
		return fmt.Errorf("worktree reset requires resolved commit IDs")
	}
	var cleanupIdentity os.FileInfo
	if verify != nil || cleanSeeds && seededPaths != nil {
		worktree, err := openDirectoryNoFollow(worktreePath)
		if err != nil {
			return err
		}
		defer worktree.Close()
		cleanupIdentity, err = worktree.Stat()
		if err != nil || !cleanupIdentity.IsDir() {
			return fmt.Errorf("refusing to clean replaced worktree %s", worktreePath)
		}
	}
	move, err := lockHead(worktreePath, ref, expectedHead)
	if err != nil {
		return err
	}
	defer move.abort()

	if requireClean {
		dirty, err := IsDirty(worktreePath)
		if err != nil {
			return err
		}
		if dirty {
			// A clean-only caller names the change; a nil verdict must still
			// refuse, because the tree is dirty and nothing was reset.
			if verify != nil {
				if err := verify(); err != nil {
					return err
				}
			}
			return fmt.Errorf("worktree became dirty after safety check")
		}
	}
	if verify != nil {
		if err := verify(); err != nil {
			return err
		}
		// The verdict is about the directory recorded before HEAD was locked.
		// Refuse before the first write when another directory now sits at the
		// path, seeded files or not: every step below acts by pathname.
		root, worktree, err := openCleanupRoot(worktreePath, cleanupIdentity, authenticateLinkedWorktree)
		if err != nil {
			return err
		}
		root.Close()
		worktree.Close()
	}
	rollback := func(step string, cause error) error {
		if verify == nil {
			return fmt.Errorf("%s failed: %w", step, cause)
		}
		root, worktree, err := openCleanupRoot(worktreePath, cleanupIdentity, authenticateLinkedWorktree)
		if err != nil {
			return fmt.Errorf("%s failed: %w (restore skipped because worktree was replaced: %v)", step, cause, err)
		}
		root.Close()
		worktree.Close()
		_, restoreErr := runGit(worktreePath, "read-tree", "--reset", "-u", expectedHead)
		if restoreErr != nil {
			return fmt.Errorf("%s failed: %w (also could not restore HEAD %s: %v)", step, cause, expectedHead, restoreErr)
		}
		return fmt.Errorf("%s failed: %w", step, cause)
	}
	if cleanSeeds && seededPaths != nil {
		if err := removeSeededPaths(worktreePath, seededPaths, cleanupIdentity); err != nil {
			return rollback("remove seeded paths", err)
		}
	}
	if _, err := runGit(worktreePath, "read-tree", "--reset", "-u", ref); err != nil {
		return rollback("read-tree reset", err)
	}
	cleanFlags := "-fd"
	if removeNestedRepos {
		cleanFlags = "-ffd"
	}
	if _, err := runGit(worktreePath, "clean", cleanFlags); err != nil {
		return rollback("git clean", err)
	}
	if err := commitHeadMove(move); err != nil {
		return rollback("commit reset HEAD", err)
	}
	return nil
}

// commitHeadMove publishes a reset's new HEAD. It is a variable so tests can
// fail the last step of a reset after the tree was already rewritten.
var commitHeadMove = func(move headMove) error { return move.commit() }

// headMove holds a worktree's HEAD lock across a reset; commit moves HEAD to the reset target and releases it.
type headMove interface {
	commit() error
	abort()
}

// lockHead locks worktreePath's HEAD and refuses when it is no longer expectedHead.
// Reftable storage ignores the worktree's HEAD file, so there HEAD moves through
// a prepared `git update-ref --stdin` transaction. The files storage keeps git's
// HEAD.lock protocol, which needs no particular git version: the transaction
// verbs arrived in git 2.27 and could deadlock until 2.34, while reftable needs 2.45.
func lockHead(worktreePath, newHead, expectedHead string) (headMove, error) {
	reftable, err := usesReftable(worktreePath)
	if err != nil {
		return nil, err
	}
	if reftable {
		update, err := prepareHeadUpdate(worktreePath, newHead, expectedHead)
		if err != nil {
			return nil, fmt.Errorf("cannot lock worktree HEAD: %w", err)
		}
		return update, nil
	}
	return lockHeadFile(worktreePath, newHead, expectedHead)
}

func usesReftable(worktreePath string) (bool, error) {
	cmd := exec.Command("git", "config", "--get", "extensions.refStorage")
	cmd.Dir = worktreePath
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return false, nil
		}
		return false, fmt.Errorf("read ref storage of %s: %w", worktreePath, err)
	}
	return strings.EqualFold(strings.TrimSpace(string(out)), "reftable"), nil
}

// headFileLock uses git's HEAD.lock protocol with the ownership witness from head_lock.go.
type headFileLock struct {
	file               *os.File
	headPath, lockPath string
	newHead            string
	unlock             func()
}

func lockHeadFile(worktreePath, newHead, expectedHead string) (*headFileLock, error) {
	headPath, err := gitPath(worktreePath, "HEAD")
	if err != nil {
		return nil, err
	}
	lockPath := headPath + ".lock"
	file, unlock, err := openHeadLock(worktreePath, headPath)
	if err != nil {
		return nil, err
	}
	l := &headFileLock{file: file, headPath: headPath, lockPath: lockPath, newHead: newHead, unlock: unlock}
	head, err := worktreeHead(worktreePath)
	if err != nil {
		l.abort()
		return nil, err
	}
	if head != expectedHead {
		l.abort()
		return nil, fmt.Errorf("worktree HEAD changed since safety check: was %s, now %s", expectedHead, head)
	}
	return l, nil
}

func (l *headFileLock) commit() error {
	if _, err := fmt.Fprintf(l.file, "%s\n", l.newHead); err != nil {
		return err
	}
	if err := l.file.Sync(); err != nil {
		return err
	}
	if err := l.file.Close(); err != nil {
		return err
	}
	if err := replaceFile(l.lockPath, l.headPath); err != nil {
		return err
	}
	return nil
}

func (l *headFileLock) abort() {
	l.unlock()
}

// headUpdate is a prepared `git update-ref --stdin` transaction moving a worktree's HEAD; git holds HEAD's lock until it ends.
type headUpdate struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	stderr bytes.Buffer
	ended  bool
}

func prepareHeadUpdate(worktreePath, newHead, oldHead string) (*headUpdate, error) {
	// Hooks stay off: a reference-transaction hook runs in the worktree at prepare and could dirty the slot being reset.
	u := &headUpdate{cmd: exec.Command("git", "-c", "core.hooksPath="+os.DevNull, "update-ref", "--stdin")}
	u.cmd.Dir = worktreePath
	u.cmd.Stderr = &u.stderr
	stdin, err := u.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := u.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := u.cmd.Start(); err != nil {
		return nil, err
	}
	u.stdin, u.stdout = stdin, bufio.NewReader(stdout)
	commands := fmt.Sprintf("start\noption no-deref\nupdate HEAD %s %s\nprepare\n", newHead, oldHead)
	if err := u.request(commands, "start: ok", "prepare: ok"); err != nil {
		return nil, err
	}
	return u, nil
}

func (u *headUpdate) commit() error {
	if err := u.request("commit\n", "commit: ok"); err != nil {
		return err
	}
	return u.end()
}

// abort ends an uncommitted transaction; git rolls it back when its input closes.
func (u *headUpdate) abort() {
	_ = u.end()
}

func (u *headUpdate) request(commands string, replies ...string) error {
	if _, err := io.WriteString(u.stdin, commands); err != nil {
		return u.failure(err)
	}
	for _, want := range replies {
		line, err := u.stdout.ReadString('\n')
		if err != nil {
			return u.failure(err)
		}
		if got := strings.TrimSpace(line); got != want {
			return u.failure(fmt.Errorf("unexpected reply %q, want %q", got, want))
		}
	}
	return nil
}

func (u *headUpdate) failure(err error) error {
	_ = u.end()
	if msg := strings.TrimSpace(u.stderr.String()); msg != "" {
		return fmt.Errorf("git update-ref: %s", msg)
	}
	return fmt.Errorf("git update-ref: %w", err)
}

func (u *headUpdate) end() error {
	if u.ended {
		return nil
	}
	u.ended = true
	_ = u.stdin.Close()
	return u.cmd.Wait()
}

func resolveResetRef(worktreePath, branch string) (string, error) {
	repoRoot, err := runGit(worktreePath, "rev-parse", "--show-toplevel")
	if err != nil {
		repoRoot = worktreePath
	}
	ref := branchRef(repoRoot, branch)
	return refCommit(worktreePath, ref)
}

func worktreeHead(worktreePath string) (string, error) {
	return runGit(worktreePath, "rev-parse", "--verify", "HEAD^{commit}")
}

func gitPath(worktreePath, name string) (string, error) {
	out, err := runGit(worktreePath, "rev-parse", "--path-format=absolute", "--git-path", name)
	if err == nil {
		return filepath.Clean(filepath.FromSlash(out)), nil
	}
	gitDir, dirErr := runGit(worktreePath, "rev-parse", "--absolute-git-dir")
	if dirErr != nil {
		return "", err
	}
	rel, relErr := runGit(worktreePath, "rev-parse", "--git-path", name)
	if relErr != nil {
		return "", err
	}
	p := filepath.FromSlash(rel)
	if !filepath.IsAbs(p) {
		p = filepath.Join(filepath.FromSlash(gitDir), p)
	}
	return filepath.Clean(p), nil
}

func isCommitID(s string) bool {
	n := len(s)
	if n != 40 && n != 64 {
		return false
	}
	for i := 0; i < n; i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// IsWorktreeSafeToReset reports whether worktreePath can be reset to branch
// without discarding committed work and returns the immutable reset target and
// the worktree HEAD recorded at check time. Callers must pass both to
// ResetWorktreeToRef so verification and reset share one target and a later
// HEAD change is refused. The check fails closed when the target or HEAD
// cannot be resolved.
func IsWorktreeSafeToReset(worktreePath, branch string) (bool, string, string, error) {
	ref, err := resolveResetRef(worktreePath, branch)
	if err != nil {
		return false, "", "", err
	}
	head, err := worktreeHead(worktreePath)
	if err != nil {
		return false, "", "", err
	}
	safe, err := IsHeadMergedIntoRef(worktreePath, ref)
	return safe, ref, head, err
}

func removeSeededPaths(worktreePath string, paths []string, expected os.FileInfo) error {
	return removeSeededPathsAuthenticated(worktreePath, paths, expected, authenticateLinkedWorktree)
}

func removeSeededPathsAuthenticated(worktreePath string, paths []string, expected os.FileInfo, authenticate func(*os.Root, string) error) error {
	for _, name := range paths {
		if name == "" || path.IsAbs(name) || path.Clean(name) != name || strings.ContainsAny(name, "\\\x00") {
			return fmt.Errorf("invalid seeded path %q", name)
		}
		first := strings.SplitN(name, "/", 2)[0]
		if strings.EqualFold(first, ".git") || strings.EqualFold(first, ".jj") {
			return fmt.Errorf("invalid seeded path %q", name)
		}
	}
	root, worktree, err := openCleanupRoot(worktreePath, expected, authenticate)
	if err != nil {
		return err
	}
	defer root.Close()
	defer worktree.Close()
	for _, name := range paths {
		if err := root.Remove(filepath.FromSlash(name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func RemoveSeededPaths(worktreePath string, paths []string) error {
	return removeSeededPathsFromWorktree(worktreePath, paths, authenticateLinkedWorktree)
}

func RemoveSeededPathsFromJJWorkspace(worktreePath string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	if err := removeSeededPathsFromWorktree(worktreePath, paths, authenticateJJWorkspace); err != nil {
		return err
	}
	return RemoveJJSeedAuthentication(worktreePath)
}

// PrepareJJSeededCleanup hardlinks the workspace's store pointer into the
// authentication directory beside it, so the later cleanup can authenticate
// itself. Treehouse removes the entries but never the directory. Repositories
// whose worktrees share that parent share the directory while taking
// independent pool state locks, so no pool can prove it is unused. A slot
// worktree_path placed outside the pool therefore leaves the directory behind;
// removing the directory safely needs a lock across pools. Its entries do get
// dropped: pool removal unlinks them, and the removal routes that never reach
// RemoveJJSeedAuthentication drop them themselves.
//
// An entry a removed workspace left behind does NOT make its path unusable.
// jjSeedAuthenticationPath keys the entry on the worktree's own absolute path,
// so the only workspace it can ever authenticate is the one at worktreePath -
// which exists right now, and whose store pointer is markerPath. An occupant
// that is not that file authenticates nothing, so the marker is relinked over
// it. Without that, one failed cleanup would leave the path permanently
// unseedable and only a manual delete would repair it.
func PrepareJJSeededCleanup(worktreePath string) error {
	authPath := jjSeedAuthenticationPath(worktreePath)
	if err := os.MkdirAll(filepath.Dir(authPath), 0o700); err != nil {
		return fmt.Errorf("creating jj seed authentication directory: %w", err)
	}
	markerPath := filepath.Join(worktreePath, ".jj", "repo")
	err := os.Link(markerPath, authPath)
	if err == nil {
		return nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("authenticating seeded jj workspace: %w", err)
	}
	if sameFilePath(markerPath, authPath) {
		return nil
	}
	// Anything but a plain file is not something treehouse wrote, so name it
	// rather than replace it.
	if info, statErr := os.Lstat(authPath); statErr != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("authenticating seeded jj workspace: %s is occupied and is not an authentication entry", authPath)
	}
	if err := relinkJJSeedAuthentication(markerPath, authPath); err != nil {
		return fmt.Errorf("authenticating seeded jj workspace: %w", err)
	}
	return nil
}

// relinkJJSeedAuthentication points authPath at markerPath in a single rename,
// so no instant exists in which the path holds no authentication at all.
func relinkJJSeedAuthentication(markerPath, authPath string) error {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	staging := filepath.Join(filepath.Dir(authPath), ".relink-"+hex.EncodeToString(nonce[:]))
	if err := os.Link(markerPath, staging); err != nil {
		return err
	}
	if err := os.Rename(staging, authPath); err != nil {
		_ = os.Remove(staging)
		return err
	}
	return nil
}

func sameFilePath(left, right string) bool {
	leftInfo, leftErr := os.Stat(left)
	rightInfo, rightErr := os.Stat(right)
	return leftErr == nil && rightErr == nil && os.SameFile(leftInfo, rightInfo)
}

func AuthenticateJJSeededCleanup(worktreePath string) error {
	worktree, err := openDirectoryNoFollow(worktreePath)
	if err != nil {
		return err
	}
	defer worktree.Close()
	expected, err := worktree.Stat()
	if err != nil {
		return err
	}
	root, pinned, err := openCleanupRoot(worktreePath, expected, authenticateJJWorkspace)
	if err != nil {
		return err
	}
	root.Close()
	return pinned.Close()
}

func RemoveJJSeedAuthentication(worktreePath string) error {
	authPath := jjSeedAuthenticationPath(worktreePath)
	return quarantineAndRemoveJJAuthentication(authPath, func(candidate string) bool {
		auth, authErr := os.Stat(candidate)
		marker, markerErr := os.Stat(filepath.Join(worktreePath, ".jj", "repo"))
		return authErr == nil && markerErr == nil && os.SameFile(marker, auth)
	})
}

func JJSeedAuthenticationIdentity(worktreePath string) (string, error) {
	return fileIdentity(jjSeedAuthenticationPath(worktreePath))
}

func RemoveStaleJJSeedAuthentication(worktreePath, expectedIdentity string) error {
	authPath := jjSeedAuthenticationPath(worktreePath)
	if _, err := os.Stat(worktreePath); err == nil || !os.IsNotExist(err) {
		return fmt.Errorf("refusing to remove jj seed authentication while workspace exists at %s", worktreePath)
	}
	return quarantineAndRemoveJJAuthentication(authPath, func(candidate string) bool {
		info, statErr := os.Lstat(candidate)
		identity, identityErr := fileIdentity(candidate)
		return statErr == nil && info.Mode().IsRegular() && identityErr == nil && identity == expectedIdentity
	})
}

var jjAuthenticationQuarantined = func(string) {}

func quarantineAndRemoveJJAuthentication(authPath string, verify func(string) bool) error {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	quarantinePath := filepath.Join(filepath.Dir(authPath), ".quarantine-"+hex.EncodeToString(nonce[:]))
	if err := os.Rename(authPath, quarantinePath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	jjAuthenticationQuarantined(authPath)
	if !verify(quarantinePath) {
		if err := os.Link(quarantinePath, authPath); err == nil {
			_ = os.Remove(quarantinePath)
		}
		return fmt.Errorf("refusing to remove unowned jj seed authentication %s", authPath)
	}
	return os.Remove(quarantinePath)
}

func jjSeedAuthenticationPath(worktreePath string) string {
	abs, err := filepath.Abs(worktreePath)
	if err != nil {
		abs = filepath.Clean(worktreePath)
	}
	digest := sha256.Sum256([]byte(abs))
	return filepath.Join(filepath.Dir(abs), ".treehouse-jj-seed-auth", fmt.Sprintf("%x", digest[:16]))
}

func removeSeededPathsFromWorktree(worktreePath string, paths []string, authenticate func(*os.Root, string) error) error {
	worktree, err := openDirectoryNoFollow(worktreePath)
	if err != nil {
		return err
	}
	defer worktree.Close()
	expected, err := worktree.Stat()
	if err != nil {
		return err
	}
	return removeSeededPathsAuthenticated(worktreePath, paths, expected, authenticate)
}

func openCleanupRoot(worktreePath string, expected os.FileInfo, authenticate func(*os.Root, string) error) (*os.Root, *os.File, error) {
	// Keep the no-follow handle open so a pathname swap cannot redirect cleanup.
	worktree, err := openDirectoryNoFollow(worktreePath)
	if err != nil {
		return nil, nil, err
	}
	current, err := worktree.Stat()
	if err != nil || !current.IsDir() || current.Mode()&os.ModeSymlink != 0 || !os.SameFile(expected, current) {
		worktree.Close()
		return nil, nil, fmt.Errorf("refusing to clean replaced worktree %s", worktreePath)
	}
	root, err := openRootUnchanged(worktreePath, expected)
	if err != nil {
		worktree.Close()
		return nil, nil, err
	}
	if err := authenticate(root, worktreePath); err != nil {
		root.Close()
		worktree.Close()
		return nil, nil, err
	}
	return root, worktree, nil
}

func authenticateJJWorkspace(root *os.Root, worktreePath string) error {
	marker, err := root.Lstat(".jj")
	if err != nil || !marker.IsDir() || marker.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to clean unregistered worktree %s", worktreePath)
	}
	repo, err := root.Lstat(filepath.Join(".jj", "repo"))
	if err != nil || !repo.Mode().IsRegular() {
		return fmt.Errorf("refusing to clean unregistered worktree %s", worktreePath)
	}
	markerFile, err := root.Open(filepath.Join(".jj", "repo"))
	if err != nil {
		return err
	}
	defer markerFile.Close()
	markerInfo, err := markerFile.Stat()
	if err != nil {
		return err
	}
	authInfo, err := os.Stat(jjSeedAuthenticationPath(worktreePath))
	if err != nil || !os.SameFile(markerInfo, authInfo) {
		return fmt.Errorf("refusing to clean unregistered worktree %s", worktreePath)
	}
	return nil
}

func authenticateLinkedWorktree(root *os.Root, worktreePath string) error {
	marker, err := root.Lstat(".git")
	if err != nil || !marker.Mode().IsRegular() {
		return fmt.Errorf("refusing to clean unregistered worktree %s", worktreePath)
	}
	contents, err := root.ReadFile(".git")
	if err != nil {
		return err
	}
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(contents)), "gitdir: ")
	if !ok || gitDir == "" {
		return fmt.Errorf("refusing to clean unregistered worktree %s", worktreePath)
	}
	_, backlink, err := resolveWorktreeRegistration(worktreePath, gitDir)
	if err != nil {
		return fmt.Errorf("refusing to clean unregistered worktree %s", worktreePath)
	}
	backlinkInfo, err := os.Stat(backlink)
	if err != nil || !os.SameFile(marker, backlinkInfo) {
		return fmt.Errorf("refusing to clean unregistered worktree %s", worktreePath)
	}
	return nil
}

func DetachWorktree(worktreePath string) error {
	headPath, err := gitPath(worktreePath, "HEAD")
	if err != nil {
		return err
	}
	guard, err := takeHeadGuard(headPath)
	if err != nil {
		return err
	}
	defer guard.Close()
	if err := recoverHeadLock(worktreePath, headPath); err != nil {
		return err
	}
	_, err = runGit(worktreePath, "checkout", "--detach")
	return err
}

// DefaultBranchMergeRef returns the fully qualified ref used for merge safety checks.
// Repositories with origin use the current remote default tracking ref and fail
// closed if that local tracking ref does not match remote HEAD; local-only
// repositories use the local default branch ref.
func DefaultBranchMergeRef(repoRoot string) (string, error) {
	if HasRemote(repoRoot, "origin") {
		branch, sha, err := remoteDefaultBranch(repoRoot, "origin")
		if err != nil {
			return "", err
		}
		ref := remoteTrackingRef("origin", branch)
		localSHA, err := refCommit(repoRoot, ref)
		if err != nil {
			return "", fmt.Errorf("%s is unavailable", ref)
		}
		if localSHA != sha {
			return "", fmt.Errorf("%s is stale: expected %s, got %s", ref, sha, localSHA)
		}
		return ref, nil
	}

	branch, err := GetDefaultBranch(repoRoot)
	if err != nil {
		return "", err
	}
	ref := "refs/heads/" + branch
	if _, err := refCommit(repoRoot, ref); err != nil {
		return "", fmt.Errorf("%s is unavailable", ref)
	}
	return ref, nil
}

func refCommit(repoRoot, ref string) (string, error) {
	return runGit(repoRoot, "rev-parse", "--verify", ref+"^{commit}")
}

func remoteDefaultBranch(repoRoot, remote string) (string, string, error) {
	out, err := runGit(repoRoot, "ls-remote", "--symref", remote, "HEAD")
	if err != nil {
		return "", "", err
	}
	var branch string
	var sha string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "ref:" && fields[2] == "HEAD" {
			if value, ok := strings.CutPrefix(fields[1], "refs/heads/"); ok {
				branch = value
			}
			continue
		}
		if len(fields) == 2 && fields[1] == "HEAD" {
			sha = fields[0]
		}
	}
	if branch == "" {
		return "", "", fmt.Errorf("cannot determine %s default branch", remote)
	}
	if sha == "" {
		return "", "", fmt.Errorf("cannot determine %s default branch commit", remote)
	}
	return branch, sha, nil
}

// IsHeadMergedIntoDefault reports whether HEAD is merged into DefaultBranchMergeRef.
func IsHeadMergedIntoDefault(repoRoot, worktreePath string) (bool, string, error) {
	ref, err := DefaultBranchMergeRef(repoRoot)
	if err != nil {
		return false, "", err
	}

	merged, err := IsHeadMergedIntoRef(worktreePath, ref)
	return merged, ref, err
}

// IsHeadMergedIntoRef reports whether worktreePath's HEAD is merged into ref.
// Ancestry is the fast proof; when it is absent, a path-scoped tree comparison
// detects a squash merge without treating unrelated target-branch changes as a
// mismatch.
func IsHeadMergedIntoRef(worktreePath, ref string) (bool, error) {
	cmd := exec.Command("git", "merge-base", "--is-ancestor", "HEAD", ref)
	cmd.Dir = worktreePath
	out, err := cmd.CombinedOutput()
	if err == nil {
		return true, nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
		return isHeadContentMergedIntoRef(worktreePath, ref)
	}
	return false, fmt.Errorf("git merge-base --is-ancestor HEAD %s: %s", ref, strings.TrimSpace(string(out)))
}

func isHeadContentMergedIntoRef(worktreePath, ref string) (bool, error) {
	cmd := exec.Command("git", "merge-base", "HEAD", ref)
	cmd.Dir = worktreePath
	out, err := cmd.CombinedOutput()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return false, fmt.Errorf("git merge-base HEAD %s returned no common ancestor", ref)
		}
		return false, fmt.Errorf("git merge-base HEAD %s: %s", ref, strings.TrimSpace(string(out)))
	}
	base := strings.TrimSpace(string(out))
	if base == "" {
		return false, fmt.Errorf("git merge-base HEAD %s returned no common ancestor", ref)
	}

	baseTree, err := readTree(worktreePath, base)
	if err != nil {
		return false, err
	}
	headTree, err := readTree(worktreePath, "HEAD")
	if err != nil {
		return false, err
	}
	targetTree, err := readTree(worktreePath, ref)
	if err != nil {
		return false, err
	}

	hasDelta := false
	for path, baseEntry := range baseTree {
		if baseEntry == headTree[path] {
			continue
		}
		hasDelta = true
		if headTree[path] != targetTree[path] {
			return false, nil
		}
	}
	for path, headEntry := range headTree {
		if _, ok := baseTree[path]; ok {
			continue
		}
		hasDelta = true
		if headEntry != targetTree[path] {
			return false, nil
		}
	}
	if !hasDelta {
		return false, nil
	}
	return true, nil
}

func readTree(repoRoot, ref string) (map[string]string, error) {
	out, err := runGitRaw(repoRoot, "ls-tree", "-r", "-z", "--full-tree", ref)
	if err != nil {
		return nil, err
	}

	tree := make(map[string]string)
	for len(out) > 0 {
		end := bytes.IndexByte(out, 0)
		if end == -1 {
			return nil, fmt.Errorf("git ls-tree %s returned malformed NUL-delimited output", ref)
		}
		record := out[:end]
		out = out[end+1:]
		separator := bytes.IndexByte(record, '\t')
		if separator == -1 || separator == len(record)-1 {
			return nil, fmt.Errorf("git ls-tree %s returned malformed tree entry", ref)
		}
		path := string(record[separator+1:])
		if _, exists := tree[path]; exists {
			return nil, fmt.Errorf("git ls-tree %s returned duplicate path %q", ref, path)
		}
		tree[path] = string(record[:separator])
	}
	return tree, nil
}

// IsDirty reports tracked or untracked changes, ignoring status.showUntrackedFiles.
func IsDirty(worktreePath string) (bool, error) {
	out, err := runGit(worktreePath, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return false, err
	}
	return out != "", nil
}

func runGit(dir string, args ...string) (string, error) {
	out, err := runGitRaw(dir, args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func runGitRaw(dir string, args ...string) ([]byte, error) {
	return execGit(dir, true, args...)
}

func execGit(dir string, pinSubmoduleRecurse bool, args ...string) ([]byte, error) {
	gitArgs := args
	if pinSubmoduleRecurse {
		gitArgs = append([]string{"-c", "submodule.recurse=false"}, args...)
	}
	cmd := exec.Command("git", gitArgs...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, err
	}
	return out, nil
}

// Backend adapts this package's functions to the vcs.Backend interface. All
// methods delegate to the package-level implementations so behavior is
// identical whether callers use the interface or the functions directly.
type Backend struct{}

// New returns the git backend.
func New() *Backend { return &Backend{} }

func (*Backend) Name() string { return "git" }

func (*Backend) FindRepoRootFrom(dir string) (string, error)     { return FindRepoRootFrom(dir) }
func (*Backend) FindMainRepoRootFrom(dir string) (string, error) { return FindMainRepoRootFrom(dir) }
func (*Backend) GetDefaultBranch(repoRoot string) (string, error) {
	return GetDefaultBranch(repoRoot)
}
func (*Backend) CommonGitDir(dir string) (string, error)      { return CommonGitDir(dir) }
func (*Backend) HasRemote(repoRoot, name string) bool         { return HasRemote(repoRoot, name) }
func (*Backend) GetRemoteURL(repoRoot string) (string, error) { return GetRemoteURL(repoRoot) }
func (*Backend) AddWorktree(repoRoot, path, branch string) error {
	return AddWorktree(repoRoot, path, branch)
}
func (*Backend) SeedWorktree(repoRoot, worktreePath string, manifest []byte) ([]string, error) {
	return SeedWorktreeWithInventory(repoRoot, worktreePath, manifest)
}
func (*Backend) RemoveWorktree(repoRoot, path string) error {
	return RemoveWorktree(repoRoot, path)
}
func (*Backend) RemoveCleanWorktree(repoRoot, path string) error {
	return RemoveCleanWorktree(repoRoot, path)
}
func (*Backend) Fetch(repoRoot string) error { return Fetch(repoRoot) }
func (*Backend) ResetWorktree(worktreePath, branch string) error {
	return ResetWorktree(worktreePath, branch)
}
func (*Backend) ResetWorktreeWithSeededPaths(worktreePath, branch string, seededPaths []string) error {
	return ResetWorktreeWithSeededPaths(worktreePath, branch, seededPaths)
}
func (*Backend) ResetWorktreeToRef(worktreePath, ref, expectedHead string, requireClean bool) error {
	return ResetWorktreeToRef(worktreePath, ref, expectedHead, requireClean)
}
func (*Backend) ResetWorktreeToRefWithSeededPaths(worktreePath, ref, expectedHead string, requireClean bool, seededPaths []string) error {
	return ResetWorktreeToRefWithSeededPaths(worktreePath, ref, expectedHead, requireClean, seededPaths)
}
func (*Backend) IsWorktreeSafeToReset(worktreePath, branch string) (bool, string, string, error) {
	return IsWorktreeSafeToReset(worktreePath, branch)
}
func (*Backend) DetachWorktree(worktreePath string) error { return DetachWorktree(worktreePath) }
func (*Backend) DefaultBranchMergeRef(repoRoot string) (string, error) {
	return DefaultBranchMergeRef(repoRoot)
}
func (*Backend) IsHeadMergedIntoRef(worktreePath, ref string) (bool, error) {
	return IsHeadMergedIntoRef(worktreePath, ref)
}
func (*Backend) IsDirty(worktreePath string) (bool, error) { return IsDirty(worktreePath) }

// UncommittedWork describes the local changes a reset would discard, or ""
// when there are none. It uses the recovery check rather than IsDirty, because
// it also sees edits hidden by skip-worktree, assume-unchanged, or a
// submodule's ignore setting, and it fails closed.
func UncommittedWork(worktreePath string) string {
	untracked, reason := RecoveryWorktree(worktreePath)
	if reason != "" {
		return reason
	}
	if len(untracked) > 0 {
		return fmt.Sprintf("%d untracked path(s) are present, starting with %s", len(untracked), untracked[0])
	}
	return ""
}

// IsCommitLanded reports whether every commit reachable from commit is
// contained in a remote-tracking ref or the local base branch. It fails closed.
func IsCommitLanded(worktreePath, commit, base string) bool {
	return isCommitID(commit) && commitContained(worktreePath, commit, base)
}

// ResetWorktreeToRefVerified is ResetWorktreeToRefWithSeededPaths with
// requireClean, plus verify, run under HEAD's lock immediately before anything
// is removed or rewritten.
func ResetWorktreeToRefVerified(worktreePath, ref, expectedHead string, seededPaths []string, verify func() error) error {
	return resetWorktreeToRef(worktreePath, ref, expectedHead, true, seededPaths, true, false, verify)
}

// IsOriginAccessError reports whether err reads like a failure to reach or
// use the origin remote, in git's own vocabulary. The patterns lived in the
// pool package before backends existed; they are owned here now so pool code
// never string-matches one backend's errors.
func IsOriginAccessError(err error) bool {
	if err == nil {
		return false
	}
	detail := err.Error()
	return strings.Contains(detail, "git ls-remote") ||
		strings.Contains(detail, "Could not read from remote repository") ||
		strings.Contains(detail, "does not appear to be a git repository") ||
		strings.Contains(detail, "repository") && strings.Contains(detail, "not found")
}

func gitOutput(dir string, stdin []byte, args ...string) ([]byte, error) {
	return gitOutputEnv(dir, nil, stdin, args...)
}

func gitOutputEnv(dir string, env []string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	cmd.Stdin = bytes.NewReader(stdin)
	out, err := cmd.Output()
	return out, err
}
