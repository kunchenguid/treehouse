package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/BurntSushi/toml"
	"github.com/kunchenguid/treehouse/v3/internal/vcs"
)

type Config struct {
	MaxTrees int `toml:"max_trees"`
	// MaxTreesSource records which layer supplied MaxTrees, for status and
	// the pool-full diagnosis. It is never read from or written to TOML.
	MaxTreesSource MaxTreesSource `toml:"-"`
	Root           string         `toml:"root"`
	// BaseBranch names the branch new and recycled worktrees are cut from.
	// Empty (the default) infers it from the repository. When set, an
	// unresolvable branch fails the acquisition instead of falling back.
	// Overridden per invocation by `treehouse get --base`.
	BaseBranch string `toml:"base_branch,omitempty"`
	// WorktreePath is the template for the directory a NEWLY created pool slot
	// is placed in. Empty (the default) keeps the built-in
	// {pool}/{slot}/{repo} layout. Worktrees already in the pool keep the path
	// recorded in state either way. Overridden per invocation by
	// `treehouse get --worktree-path`; internal/pool/worktree_path.go owns the
	// placeholder vocabulary and the rules a template must satisfy.
	WorktreePath string `toml:"worktree_path,omitempty"`
	// APFSSharing is "off" (default) or "fresh" for opt-in tracked-file
	// sharing in newly created Git slots. It never changes existing slots.
	APFSSharing string `toml:"apfs_sharing,omitempty"`
	// VCS selects the version-control backend. Git is the default
	// everywhere; set "jj" to opt in to the Jujutsu backend. The vcs
	// package parses the config files itself at backend selection time
	// (TREEHOUSE_VCS, then the repo-root treehouse.toml, then the
	// user-level config.toml), and a jj opt-in applies only where a .jj
	// directory actually exists. Pooled jj workspaces inherit the opt-in
	// from their main repository root. An unrecognized value is ignored
	// (git stays the default) with a one-time stderr warning naming the
	// value and its source.
	VCS string `toml:"vcs,omitempty"`
	// UniqueLeaf makes each new pool worktree's own directory name unique
	// within the pool ("<repo>-<slot>") instead of the repository name every
	// slot shares. Tooling that derives per-checkout identity from the working
	// directory's last path segment -- test-database names, container names,
	// cache keys -- otherwise reads every slot as the same checkout.
	// Off (the default) keeps today's layout. Existing slots keep the path
	// recorded in pool state, so turning this on never moves, renames, or
	// invalidates a worktree that already exists.
	// Overridden per invocation by `treehouse get --unique-leaf` and the
	// TREEHOUSE_UNIQUE_LEAF environment variable.
	UniqueLeaf bool  `toml:"unique_leaf,omitempty"`
	Hooks      Hooks `toml:"hooks,omitempty"`
}

// MaxTreesOrigin names the layer an effective max_trees came from.
type MaxTreesOrigin string

const (
	// MaxTreesDefault is the built-in default; no config file set max_trees.
	MaxTreesDefault MaxTreesOrigin = "default"
	// MaxTreesRepo is max_trees in the repo-level treehouse.toml.
	MaxTreesRepo MaxTreesOrigin = "repo"
	// MaxTreesUser is max_trees in the user-level config.toml.
	MaxTreesUser MaxTreesOrigin = "user"
)

// MaxTreesSource is where the effective max_trees was read from. File is the
// config file Load used as its config layer; for the default origin it is
// empty only when no config file exists.
type MaxTreesSource struct {
	Origin MaxTreesOrigin
	File   string
}

// Describe renders the source for humans, e.g. "repo config /r/treehouse.toml".
func (s MaxTreesSource) Describe() string {
	switch s.Origin {
	case MaxTreesRepo:
		return "repo config " + s.File
	case MaxTreesUser:
		return "user config " + s.File
	default:
		return "built-in default"
	}
}

// RaiseAdvice says where to edit max_trees: the config file Load already
// uses, so the edit cannot shadow other settings. With no config file at all,
// it names the repo-level file.
func (s MaxTreesSource) RaiseAdvice(repoRoot string) string {
	file := s.File
	if file == "" {
		file = filepath.Join(repoRoot, "treehouse.toml")
	}
	return "set max_trees to a higher value in " + file
}

type Hooks struct {
	PostCreate []string `toml:"post_create,omitempty"`
	PreDestroy []string `toml:"pre_destroy,omitempty"`
	// FailOnError makes a failing post_create command fail the acquisition.
	// Off by default.
	FailOnError bool `toml:"fail_on_error,omitempty"`
}

// RootEnvVar is the environment variable that overrides the configured
// worktree root. It sits below the --root flag but above repo/user config in
// the resolution precedence (see ResolveRoot).
const RootEnvVar = "TREEHOUSE_ROOT"

// UniqueLeafEnvVar is the environment variable that overrides the configured
// unique_leaf setting. It sits below the --unique-leaf flag but above
// repo/user config in the resolution precedence (see ResolveUniqueLeaf).
const UniqueLeafEnvVar = "TREEHOUSE_UNIQUE_LEAF"

// WorktreePathEnvVar is the environment variable that overrides the configured
// worktree path template. It sits below the --worktree-path flag but above
// repo/user config, matching RootEnvVar (see ResolveWorktreePath).
const WorktreePathEnvVar = "TREEHOUSE_WORKTREE_PATH"

const APFSSharingEnvVar = "TREEHOUSE_APFS_SHARING"

// ResolveAPFSSharing honors flag > environment > repo/user config > off.
// Invalid values fail before acquisition instead of silently enabling sharing.
func ResolveAPFSSharing(flag string, cfg Config) (bool, error) {
	value := cfg.APFSSharing
	if env := os.Getenv(APFSSharingEnvVar); env != "" {
		value = env
	}
	if flag != "" {
		value = flag
	}
	switch value {
	case "", "off":
		return false, nil
	case "fresh":
		return true, nil
	default:
		return false, fmt.Errorf("invalid apfs_sharing %q: use off or fresh", value)
	}
}

func DefaultConfig() Config {
	return Config{
		MaxTrees:       16,
		MaxTreesSource: MaxTreesSource{Origin: MaxTreesDefault},
	}
}

// ResolveRoot returns the effective worktree root, honoring override precedence:
// an explicit flag value, then the TREEHOUSE_ROOT environment variable, then the
// root from repo/user config, then the built-in default (empty string, which
// ResolvePoolRoot maps to ~/.treehouse). It keeps ResolvePoolRoot pure while
// letting callers layer command-line and environment overrides on top of the
// loaded config. A relative override is resolved from the repo root exactly like
// a relative config root, so `--root .` selects an in-project pool.
func ResolveRoot(flagRoot string, cfg Config) string {
	if flagRoot != "" {
		return flagRoot
	}
	if env := os.Getenv(RootEnvVar); env != "" {
		return env
	}
	return cfg.Root
}

// ResolveUniqueLeaf reports whether newly created worktrees get a leaf
// directory unique within the pool, honoring the same override precedence as
// ResolveRoot: an explicit flag, then the TREEHOUSE_UNIQUE_LEAF environment
// variable, then unique_leaf from repo/user config, then off.
//
// A bool has no "empty" spelling the way a path does, so each layer reports
// separately whether it was set at all: flagUniqueLeaf is nil unless the caller
// typed --unique-leaf, and an unset or unparseable environment variable falls
// through to config instead of forcing a value. That keeps --unique-leaf=false
// and TREEHOUSE_UNIQUE_LEAF=0 able to turn the option back off for a single
// invocation in a pool that enables it in config.
func ResolveUniqueLeaf(flagUniqueLeaf *bool, cfg Config) bool {
	if flagUniqueLeaf != nil {
		return *flagUniqueLeaf
	}
	if env, err := strconv.ParseBool(os.Getenv(UniqueLeafEnvVar)); err == nil {
		return env
	}
	return cfg.UniqueLeaf
}

// ResolveWorktreePath returns the effective worktree path template, honoring the
// same override precedence as ResolveRoot: an explicit flag value, then the
// TREEHOUSE_WORKTREE_PATH environment variable, then repo/user config, then the
// built-in default (empty string, which keeps today's pool layout). Validation
// and expansion belong to internal/pool, which builds the path.
func ResolveWorktreePath(flagTemplate string, cfg Config) string {
	if flagTemplate != "" {
		return flagTemplate
	}
	if env := os.Getenv(WorktreePathEnvVar); env != "" {
		return env
	}
	return cfg.WorktreePath
}

func Load(repoRoot string) (Config, error) {
	cfg := DefaultConfig()

	repoPath := filepath.Join(repoRoot, "treehouse.toml")
	hasRepoConfig := false
	if _, err := os.Stat(repoPath); err == nil {
		hasRepoConfig = true
		md, err := toml.DecodeFile(repoPath, &cfg)
		if err != nil {
			return cfg, err
		}
		cfg.MaxTreesSource = MaxTreesSource{Origin: MaxTreesDefault, File: repoPath}
		if md.IsDefined("max_trees") {
			cfg.MaxTreesSource.Origin = MaxTreesRepo
		}
		// Repo-level hooks are discarded so that a command run in an
		// untrusted clone cannot execute checked-in shell. Say so, once,
		// instead of dropping them silently.
		warnRepoHooks(os.Stderr, repoPath, md)
		cfg.Hooks = Hooks{}
	}

	userCfg, hasUserConfig, err := loadUser()
	if err != nil {
		return cfg, err
	}
	if hasUserConfig {
		if !hasRepoConfig {
			cfg = userCfg
		} else {
			cfg.Hooks = userCfg.Hooks
		}
	}

	return cfg, nil
}

// LoadGlobal returns the default configuration merged with user-level config.
// It intentionally ignores repo-level config because callers may run without a
// repository context.
func LoadGlobal() (Config, error) {
	cfg := DefaultConfig()
	userCfg, hasUserConfig, err := loadUser()
	if err != nil {
		return cfg, err
	}
	if hasUserConfig {
		cfg = userCfg
	}
	return cfg, nil
}

func loadUser() (Config, bool, error) {
	cfg := DefaultConfig()
	userPath := userConfigPath()
	if userPath == "" {
		return cfg, false, nil
	}
	if _, err := os.Stat(userPath); err == nil {
		md, err := toml.DecodeFile(userPath, &cfg)
		if err != nil {
			return cfg, false, err
		}
		cfg.MaxTreesSource = MaxTreesSource{Origin: MaxTreesDefault, File: userPath}
		if md.IsDefined("max_trees") {
			cfg.MaxTreesSource.Origin = MaxTreesUser
		}
		return cfg, true, nil
	}

	return cfg, false, nil
}

// userConfigPath returns the user-level config file path, or "" when the home
// directory cannot be resolved.
func userConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "treehouse", "config.toml")
}

func ResolvePoolDir(repoRoot string, root string) (string, error) {
	// Use remote URL for the hash when available; fall back to the
	// absolute repo path for purely-local repositories.
	hashInput, err := vcs.GetRemoteURL(repoRoot)
	if err != nil {
		hashInput = repoRoot
	}

	repoName := filepath.Base(repoRoot)
	shortHash := vcs.ShortHash(hashInput)
	poolName := repoName + "-" + shortHash

	poolRoot, err := ResolvePoolRoot(repoRoot, root)
	if err != nil {
		return "", err
	}
	return filepath.Join(poolRoot, poolName), nil
}

// ResolvePoolRoot resolves the directory that contains per-repository pools.
// Relative roots require repoRoot because they are resolved from the repository
// root.
func ResolvePoolRoot(repoRoot string, root string) (string, error) {
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".treehouse"), nil
	}

	expanded := os.ExpandEnv(root)
	if !filepath.IsAbs(expanded) {
		if repoRoot == "" {
			return "", fmt.Errorf("relative treehouse root %q requires a repository", root)
		}
		expanded = filepath.Join(repoRoot, expanded)
	}
	return filepath.Join(expanded, ".treehouse"), nil
}
