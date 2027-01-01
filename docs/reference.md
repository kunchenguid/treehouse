# Treehouse reference

## How It Works

Treehouse manages a **pool of git worktrees** per repository, stored under the configured treehouse root.
The default treehouse root is `~/.treehouse/`.
You can instead keep the pool [inside the project](#in-project-storage) with `--root .`, so it lives next to the code and is removed with the project.

```
  treehouse
      │
      ▼
  Find repo root
      │
      ▼
  git fetch origin
      │
      ▼
  ┌──────────────────────────────────────────────────────┐
  │  Scan pool for a safely reusable worktree            │
  │  (this clone's, idle, unleased, clean, and HEAD      │
  │  merged into the exact reset target; skip if safety  │
  │  or clone ownership is unprovable)                   │
  └──────────┬───────────────────────────────────────────┘
             │
        ┌────┴────┐
        │  Found? │
        └────┬────┘
         yes/ \no
           /   \
          ▼     ▼
   Reset to   Create new worktree
   latest     (detached HEAD at
   default    latest default
   branch     branch)
              & add to pool
          \   /
           \ /
            ▼
  Spawn subshell in worktree
  (agent works here)
           │
           ▼
     exit subshell
           │
           ▼
  Terminate lingering worktree
  processes and verify none remain
           │
           ▼
  Reset worktree & return to pool
  (ready for next agent)
```

- **Detached HEAD by default** — without `-b` / `--branch`, worktrees use detached HEAD mode and reset to whichever of the local or remote default branch is further ahead. Pass `treehouse get -b <name>` to create and check out a new local Git branch at the acquired commit. See [Base branch](#base-branch) for base selection and branch-creation details.
- **Choosable base branch** — set `base_branch` in `treehouse.toml`, or pass `treehouse get --base <branch>`, to cut worktrees from a branch other than the repository default. Opt-in; unset keeps today's inference. This composes with `--branch`: the new branch starts at the selected base.
- **Unique worktree directory names** — pass `treehouse get --unique-leaf` (or set `unique_leaf` in `treehouse.toml`) to name new slots `<repo>-<slot>` instead of `<repo>`, so tooling that derives per-checkout identity from the directory name tells the slots apart. Opt-in; off keeps today's layout, and existing worktrees are never moved.
- **Choosable worktree path** — set `worktree_path` in `treehouse.toml`, or pass `treehouse get --worktree-path '<template>'`, to place new worktrees somewhere a tool requires instead of `{pool}/{slot}/{repo}`. Opt-in, and creation-only: worktrees already in the pool keep their recorded paths. See [Worktree path](#worktree-path).
- **Clone-correct reuse** — two local clones of the same remote share one pool, but a worktree is only ever reused by the clone it belongs to, judged by its physical Git common directory (symlinked or, on a case-insensitive filesystem, differently cased paths to one clone count as that clone). Another clone's idle worktree is skipped and left intact; if nothing reusable is left, `get` creates a new worktree up to `max_trees` and otherwise fails with a message counting the foreign and unverifiable worktrees. A worktree whose owning clone cannot be proven is never reused, and neither is any worktree when the requesting clone's own identity cannot be proven. Non-colocated jj repositories have no Git common directory, so their worktrees are never reused; `get` creates a new one each time until `max_trees` is reached.
- **Opt-in APFS sharing** - share identical large tracked files with the main checkout using independent copy-on-write clones. Default off, macOS/APFS and fresh Git slots only; existing slots and ignored output are never swept. See [APFS copy-on-write sharing](#apfs-copy-on-write-sharing).
- **No daemon** - all operations are inline CLI commands.
  Pool state is a small on-disk file, written under a lock by each command.
- **Interactive shell setup** — when opening a subshell on macOS or Linux, `treehouse`, `treehouse get`, and `treehouse enter` start `$SHELL` as an interactive login shell when it resolves to `bash`, `fish`, or `zsh`. Other shells, fallback shells, and Windows use their default invocation. A regular executable that is merely named like a supported shell but does not accept `-i -l` (for example a wrapper script at `/opt/tools/bash`) is an accepted limitation: the resolved basename is the contract, and PATH-identity probing would reject genuine second installs of the same shell.
- **In-use detection** — treehouse scans running processes and short-lived owner reservations to determine which worktrees are in-use. Reservations are persisted only while `get`, `destroy`, and `prune` lifecycle work is running.
- **Durable leases** - `treehouse get --lease` reserves a worktree as a persistent home without keeping a process inside it. Each acquisition gets an immutable random lease identity, and the lease is recorded in treehouse's own state. An ordinary lease keeps the worktree out of later `get` and `prune` until you release it with `treehouse return`. Unlike process-based in-use detection, it survives with zero processes running inside the worktree; recovered leases follow the [state recovery policy](#recovering-missing-pool-state).
- **State recovery** - treehouse writes pool state atomically via a temp file and replacement.
  If an existing state file is empty, truncated, or omits an on-disk worktree, treehouse rebuilds the missing entries. See [Recovering missing pool state](#recovering-missing-pool-state) for automatic recovery and handling slots that remain quarantined.
- **Gitignored file seeding** — commit a `.worktreeinclude` file for the default selection, or pass `get --include-file <path>` for a personal manifest. Selected local files are copied from the main checkout on each acquire. See [Seeding gitignored files](#seeding-gitignored-files).
- **Dirty detection** - treehouse treats tracked changes and untracked files as dirty, even when repository config hides untracked files from normal `git status` output.
- **Safe pruning** - By default, `treehouse prune` removes only clean, idle managed worktrees with landed HEAD commits. See [Base branch](#base-branch) for the merge rule.
  `treehouse prune --all` applies the same safety checks across every managed pool under the user-level treehouse root.
  Backing-repository-missing orphans are reported by default; `--prune-orphans` includes them as unverified prune candidates, and `--yes` is required before deletion.
  It is a dry run unless you pass `--yes`.
- **Self-healing get** - `treehouse get` clears stale git worktree bookkeeping for the exact path it is about to create (e.g. left behind by a crashed or forcibly removed worktree), so a prunable registration never wedges the pool with a "missing but already registered worktree" error. Registrations for other paths are never touched, so a live worktree that the caller cannot see (for example under another account's private pool root) is never deregistered.

## CLI Reference

| Command                    | Description                                          |
| -------------------------- | ---------------------------------------------------- |
| `treehouse`                | Get a worktree and open a subshell (alias for `get`) |
| `treehouse get`            | Acquire a worktree from the pool                     |
| `treehouse get --lease`    | Durably lease a worktree without a subshell; print its path |
| `treehouse lease <name>`   | Durably lease an existing pool worktree in place, without touching its files or git state |
| `treehouse enter <name>`   | Open a subshell in an existing worktree by name (the number from `status`), even if it is in use; pool state is left untouched |
| `treehouse status`         | Show pool status (highlights leased and current worktrees) |
| `treehouse return [path\|name]` | Release any lease and return a worktree only after verifying foreign processes stopped; the name is the number from `status` |
| `treehouse return --all`   | Return every held worktree in the current repo pool |
| `treehouse prune`          | Dry-run removal of stale idle worktrees in the current repo pool |
| `treehouse prune --all`    | Dry-run removal of stale idle worktrees across every managed pool |
| `treehouse destroy <path>` | Dry-run removal of one worktree (safe by default; `--yes` to execute) |
| `treehouse destroy <pool> --all` | Dry-run removal of every disposable worktree in that pool |
| `treehouse init`           | Create a default `treehouse.toml` config file        |
| `treehouse update`         | Update treehouse to the latest version               |

### Flags

| Command   | Flag      | Description                       |
| --------- | --------- | --------------------------------- |
| `get`     | `--lease` | Durably lease the worktree without opening a subshell; print only its path to stdout |
| `get`     | `--request-id` | Recover the same acquisition in this pool (Git only, requires `--lease`) |
| `get`     | `--lease-holder` | Optional label recorded as the lease holder (defaults to `$TREEHOUSE_LEASE_HOLDER`) |
| `get`     | `--json` | Print `path`, `lease_id`, `lease_holder`, `leased_at`, and `base_branch` as JSON (requires `--lease`) |
| `get`     | `-b`, `--branch` | Create and check out a new Git branch at the acquired commit; fails if it already exists or its name is invalid |
| `get`     | `--base` | Branch to cut this worktree from, overriding `base_branch` in config |
| `get`     | `--include-file` | Replace committed `.worktreeinclude` for this acquisition with the supplied manifest |
| `get`     | `--unique-leaf` | Name a newly created worktree directory `<repo>-<slot>` instead of `<repo>`, overriding `unique_leaf` in config |
| `get`     | `--worktree-path` | Template for a newly created worktree's directory, overriding `worktree_path` in config |
| `get`     | `--apfs-sharing` | `fresh` opts in to tracked-file sharing for new Git slots on macOS/APFS; `off` opts out (default) |
| `lease`   | `--lease-holder` | Optional label recorded as the lease holder (defaults to `$TREEHOUSE_LEASE_HOLDER`) |
| `lease`   | `--json` | Print `path`, `lease_id`, `lease_holder`, `leased_at`, and `base_branch` as JSON (`base_branch` is best-effort: empty when the slot records no explicit base and its own worktree cannot resolve a default) |
| `enter`   | `--print-path` | Print only the worktree's absolute path to stdout instead of opening a subshell (for `cd "$(treehouse enter --print-path 1)"`) |
| `status`  | `--json` | Print worktree status and lease metadata as JSON |
| `return`  | `--force` | Clean, reset, and return without prompting |
| `return`  | `--all`   | Return held worktrees in this repository's pool; skip available, damaged, and quarantined slots, a `you're here` slot nobody else holds, and a `locked` slot whose `HEAD.lock` is not Treehouse-owned |
| `return`  | `--if-lease-id` | Return only if the current lease has the expected per-acquisition identity |
| `return`  | `--if-lease-holder` | Return only if the current lease has the expected holder |
| `return`  | `--if-clean` | Return only if no live process, uncommitted or changed seeded file, or unpushed commit would be lost; otherwise exit `4` and print the blocker. Git worktrees only: jj workspaces are refused with `unsupported` |
| `prune`   | `--yes`   | Delete listed prune candidates instead of doing a dry run |
| `prune`   | `--all`   | Sweep every managed pool under the user-level treehouse root |
| `prune`   | `--global` | Alias for `--all` |
| `prune`   | `--prune-orphans` | Include backing-repository-missing orphans in prune candidates |
| `prune`   | `--verbose`, `-v` | Show detailed skip diagnostics |
| `destroy` | `--all`   | Remove all worktrees in the named pool (requires a pool path) |
| `destroy` | `--yes`   | Execute the removal instead of doing a dry run |
| `destroy` | `--include-unlanded` | Also remove dirty, unmerged, or unverified worktrees (irreversible data loss) |
| `destroy` | `--include-in-use` | Also remove worktrees with a running process or owner reservation (processes are terminated cleanly first) |
| `destroy` | `--include-leased` | Also remove a leased worktree; only when the exact path is named, never via `--all` |

### APFS copy-on-write sharing

Git worktrees already share Git's object database, but checked-out file data can still occupy separate blocks. On macOS/APFS, Treehouse can replace identical tracked files with independent copy-on-write clones of the same path in the owning main checkout. Editing either file does not change the other; deleting the source does not invalidate the clone. These are **not hardlinks**.

Opt in for one acquisition:

```sh
treehouse get --lease --apfs-sharing fresh
```

Or set `apfs_sharing = "fresh"` in `treehouse.toml` or `~/.config/treehouse/config.toml`. Precedence is `--apfs-sharing` > `TREEHOUSE_APFS_SHARING` > repo/user config > `off`. The only values are `off` and `fresh`; invalid values fail before allocation. Override a configured opt-in with `--apfs-sharing off` or `TREEHOUSE_APFS_SHARING=off`.

**Fresh Git slots only.** The pass runs after normal checkout, seeding and optional branch creation, before the slot is marked acquired, Treehouse's `post_create` hooks run, or its path is published. Reused slots, `return`, existing worktrees, and jj workspaces are never swept. Only tracked regular files at least **64 KiB** are candidates. It does not copy or share ignored `node_modules`, build directories, caches, Git metadata, or seeded files. Different source bytes are left alone; different branches are fine. Files rewritten by later builds or resets may lose sharing.

**Exclusive destination ownership is required.** Do not enable this when another editor, build, Git operation, or external watcher can write into the destination during setup. Pool leases and final stat checks are not filesystem writer locks. Treehouse conservatively skips sharing when Git `post-checkout`/`reference-transaction` hooks, custom fsmonitor hooks, or checkout filter attributes could already have started a writer. This also skips LFS-filtered checkouts. Treehouse's own hooks still run afterward as usual. The pass does not write source file content or metadata, though reading may update source access times.

The native implementation hashes the original destination and source, clones into destination-local staging, verifies the staged bytes, restores destination permissions/timestamps/xattrs and verifies them along with owner/group, hashes again, and atomically replaces the destination. Inode and ctime change; creation time is not preserved. Symlinked paths, ACLs, hardlinks, special mode/flag bits, sparse/compressed representations, different owners, and unsupported metadata are skipped. Other operating systems, non-APFS filesystems and cross-volume pairs keep ordinary copies, with the reason on stderr. No Python helper or daemon is required.

Diagnostics stay on **stderr**, including for `get --lease --json`; stdout retains its path/lease contract. `logical_bytes` is the payload cloned. `private_data_reduced_bytes` is a separate before/after APFS allocation measurement, **not** an immediate increase in volume free space: snapshots, shared extents and filesystem metadata matter. The initial checkout still needs its full allocation, and later writes need free space for private blocks. The pass adds synchronous hashing/metadata work while the pool is locked; opt-in does not guarantee a speedup.

A safe per-file clone, metadata or ENOSPC failure leaves the original in place and reports a skip/error. Detected destination/status/index/HEAD changes, cancellation, or incomplete staging cleanup fail acquisition and retain the provisional lease as quarantine, without publishing a path. Inspect the slot before returning or destroying it. SIGINT/SIGTERM unwind staging; SIGKILL can leave `.treehouse-sharing-*` directories, but the unpublished slot remains leased. Do not treat such a slot as ready for use or delete similarly named files in other worktrees.

#### Measured benefit

The pre-implementation scout measured real APFS private data on an arm64 Mac running macOS 26.6.2, using the [reference algorithm](https://gist.github.com/philippb/ad3d81d33fe4e752fd014cf16ee5ae56) on two independently created Git worktrees per public repository:

| Public corpus | Pre-pass tracked private data | Private data removed per worktree | Reduction |
|---|---:|---:|---:|
| [Godot demo projects](https://github.com/godotengine/godot-demo-projects/tree/15d4fcd70a429dfd455d6fce9d0cd004abd07373) | 324.57 MB | 301.39 MB | **92.86%** |
| [Google Fonts](https://github.com/google/fonts/tree/23e54b51ddffbc7713c583748e3bd86f62b1fa4a) | 3,059.27 MB | 2,919.83 MB | **95.44%** |

MB are decimal. The denominator includes **all tracked regular-file private data**, not just candidates; shared Git administration and inode/directory metadata are excluded. These fresh worktrees had no build/dependency output, so their whole-worktree regular-file denominators were the same. Benefits can be much smaller as a fraction of a populated worktree: another measured corpus fell from **87.97% of tracked data to 6.78% of whole regular-file data** when its installed dependencies and build output were included. Multiply per-worktree savings by your retained slot count, but account for branch differences, writes and existing sharing.

The reference pass added 7.95-8.55 seconds for Godot and 96.58-98.92 seconds for Fonts. A single native-metadata prototype trial reduced these to 2.28 and 19.18 seconds. Those are **scout prototype timings, not benchmarks or promises for the shipped Go implementation**; cold caches, metadata and workload shape matter. Default-on behavior and automatic ignored-file sharing are intentionally out of scope.

### Seeding gitignored files

Commit a `.worktreeinclude` file to seed selected gitignored files from the main checkout into each acquired Git worktree or jj workspace. This is useful for local configuration or generated files that every worktree needs but Git should not track. By default, only the committed file at the worktree's HEAD is used; a dirty or untracked `.worktreeinclude` in the main checkout is ignored, and a missing committed file is a no-op.

Manifests use `.gitignore` pattern syntax. A file must be ignored by the repository and selected by the manifest; tracked files and unignored untracked files are never copied. Use `!` to exclude a broader match:

```gitignore
.env*
!.env.local
local-config/
```

For a personal selection that does not need to be committed, pass an explicit manifest:

```sh
treehouse get --include-file ./personal.include
treehouse get --lease --include-file ./personal.include
```

The supplied manifest **replaces**, rather than extends, committed `.worktreeinclude` for this acquisition, on both new and reused slots. The manifest may be tracked, untracked, or ignored. Relative manifest paths resolve from your current directory; patterns inside the file always select files relative to the main checkout root, not the manifest's directory. There is no config setting or environment variable for this override.

Treehouse reads the supplied file once before acquisition. A missing or unreadable file is an error before any slot is created or reset, with no fallback to the committed manifest. An empty file seeds nothing. Later acquisitions without the flag use the committed default again. Return and reuse remove previously seeded files using Treehouse's recorded inventory, even if the local manifest has changed or been deleted.

Treehouse refreshes selected files whenever it creates or reuses a worktree. A regular file already at a selected path, such as one local tooling regenerated in a reused slot, is replaced with a fresh copy; an existing symlink, directory, or special file at that path fails seeding instead. On Unix-like systems, it preserves regular-file permissions, including executable bits. A source symlink becomes a regular file containing the symlink target text; Treehouse never follows it or creates a destination symlink. Rooted filesystem operations prevent selected paths and existing destination symlinks from escaping either checkout.

If seeding fails, acquisition fails too. A newly created worktree is removed; if cleanup fails, or if a reused worktree was only partly refreshed, Treehouse records it as leased and quarantined so a later `get` cannot hand it out silently. Inspect it with `treehouse status`. If status reports `damaged`, inspect and repair its VCS marker before reuse. Other recovered entries have an unknown seeded-file inventory. [Recovering missing pool state](#recovering-missing-pool-state) describes named return and its retained ignored files; [Destroying worktrees](#destroying-worktrees) gives the removal restrictions. Other quarantined worktrees can be returned after they are safe to reuse.

### Leasing a worktree (no subshell)

`treehouse get` normally opens an interactive subshell whose lifetime is the hold: when the shell exits, the worktree returns to the pool.
That is awkward for callers that need a worktree to persist as a permanent home with no long-lived process inside it.

`treehouse get --lease` is the non-interactive, durable alternative:

```sh
path=$(treehouse get --lease)
# $path is the leased worktree's absolute path; all banners went to stderr.
```

It acquires a worktree exactly like `get`, but instead of opening a subshell it marks the worktree **leased** in treehouse's persistent state. By default it prints only the worktree's absolute path to stdout; `--json` prints the lease allocation instead. Every human-facing message goes to stderr, so either output mode stays clean.

An ordinary lease keeps a worktree out of later `get` and `prune`, regardless of whether any process runs inside it, until the lease is explicitly released. Recovered leases have a separate, conservative automatic release path described in [Recovering missing pool state](#recovering-missing-pool-state).
A bulk `treehouse destroy <pool> --all` never removes it either. Once its removal checks pass, removal requires naming its exact path with `--include-leased` and any other required flags. Invalid markers still block removal. See [Destroying worktrees](#destroying-worktrees).

Pass `--lease-holder <label>` (or set `$TREEHOUSE_LEASE_HOLDER`) to record who holds the lease; `treehouse status` then shows it next to the `leased` state.

`get --lease` can only protect a worktree it acquires itself. To give a worktree that already exists - a long-lived home acquired with plain `get`, or any registered slot that predates leases - the same protection after the fact, lease it in place:

```sh
treehouse lease 3 --lease-holder secondmate-home
```

`lease` is state-only: it never resets, fetches, cleans, or checks out the worktree, so it is safe on a slot holding live work. It refuses when the name is unknown, when the registered worktree's directory no longer exists, when the slot is being destroyed, or when it is already leased (naming the holder). Leasing a worktree whose `treehouse get` shell is still running is safe: when that shell exits, `get` sees the slot is no longer its own and leaves it untouched. `treehouse return <path>` releases an in-place lease exactly like an acquired one.

Every acquisition receives a new random `lease_id`, including reacquiring the same path with the same holder. Automation can request a stable machine-readable allocation:

```sh
treehouse get --lease --lease-holder automation-A --json
# {"path":"...","lease_id":"...","lease_holder":"automation-A","leased_at":"...","base_branch":"main"}
```

Callers that already fetched the required refs can avoid another network operation with `--no-fetch`:

```sh
git fetch origin main refs/pull/123/head
treehouse get --lease --no-fetch --json
```

With `--no-fetch`, Treehouse resets or creates the worktree from existing local refs and never contacts `origin`. The caller is responsible for ensuring those refs and objects are current.

`treehouse status --json` returns an array with `name`, `path`, `status`, `branch`, `detached`, `branch_error`, `lock_error`, `recovery_reason`, `recovery_backup`, `flavor`, `lease_id`, `lease_holder`, `leased_at`, and `processes`. `recovery_reason` is set when an unsafe recovered lease remains quarantined. `recovery_backup` is the slot's recovery backup folder, set while that folder holds anything. `branch` names the checked-out branch of a git slot on a branch; it is empty for a detached HEAD, a jj slot, and a markerless (damaged) slot. `detached` is `true` only for a git slot on a detached HEAD (the state `treehouse get` leaves by default) and is omitted when false; `branch_error` is set when a slot's branch could not be read, so a read failure is never mistaken for a detached HEAD or an empty branch. `processes` is what `treehouse return` would terminate in that worktree, not every process whose working directory is inside it: the calling process and its ancestors are excluded, so running `status` from inside a pooled worktree reports what is resident in the slot instead of the shell you typed the command into. When the process table itself cannot be read, `status` is `unverified` and `processes` is empty: whether anything is running there is unknown, so the slot is not reported `available`, `dirty`, or `in-use`, and the error is printed as a warning on stderr. A lease, an owner reservation, or the slot you are standing in is still reported as such, because those facts do not depend on the scan. An invalid marker overrides those classifications as `damaged`. `flavor` is the backend the worktree's own marker identifies (`"git"` or `"jj"`) and is omitted when the marker is missing or cannot be verified. Non-leased entries use empty lease strings and a `null` timestamp. State files written before lease identities remain readable; their existing leases have an empty `lease_id` until released and acquired again.

Release a lease with `treehouse return <path>`, which terminates lingering processes and verifies that no foreign process remains before it resets the worktree, clears the lease, and returns the worktree to the pool.
If process termination or that verification fails, the command exits nonzero and leaves the worktree and lease in place instead of recycling a slot that may still be in use.
A non-interactive dirty return aborts without cleaning: prune will not reclaim that slot. Retry by pasting the printed `treehouse return --force <quoted-path>` hint (shell-quoted so copy-paste does not expand metacharacters). `--force` with no path only works from inside a repository.
When you pass an explicit path, `treehouse return` can run from outside the repository because it resolves the managed pool from that worktree path.

#### Retrying a lease

Pick a unique request ID for each logical acquisition and save it before running
`treehouse get --lease --request-id "$job_id" --json`. If you lose the result,
repeat the command in the same Git clone and pool with the same options and holder.
You can switch between path and JSON output. The holder alone never matches a request.

- A completed request returns its original path, lease ID and timestamp without fetching, resetting or running hooks again. Return clears the ID. After that, even the same ID starts a new acquisition.
- An interrupted request stays quarantined. A retry can finish a verified clean checkout or restart `post_create` from the beginning using the current user hooks. Make those hooks safe to repeat. Strict hook failures keep the reservation.
- A slot whose folder was never created is created again at the recorded commit. A reused slot that is idle, clean and still at its old commit gets the same clean-only reset again.
- A retry never replaces a file with different content. If the base has not moved, ignored files in a reused slot, such as build caches, stay. If the base moved, any ignored file that Treehouse did not copy there itself stops the retry. A file selected by `.worktreeinclude` that differs from the main copy always stops it. Files written while the retry runs are not protected.
- A kill while Git is writing files or resetting to a moved base can leave a half-written tree. The retry refuses it and the slot stays reserved. Interrupted branch creation or APFS sharing is refused too, and so is an unfinished checkout that `worktree_path` placed outside the pool, because another pool may have created it. If the slot is idle, the error prints a `treehouse return` command that only matches while the request is unfinished. Check the slot for work to keep before you run it. If that fails on a stale Git `index.lock`, make sure no Git process uses the slot before removing the lock. If the first checkout of a new slot was cut off, Git may not have written an index yet, so the command can still fail to detach the slot: once you have checked for work to keep, run it again with `--force`, which discards every file in the slot without asking.
- A slot whose Git worktree was moved or replaced, or whose path another slot also uses, is refused without a return command. Run `treehouse status` and inspect it first. This also applies to a completed request.
- If resetting a slot fails for any reason other than a `HEAD` lock, the request keeps that slot and stops instead of trying another one.
- Stop hook processes that survived the first attempt before you retry. Treehouse only sees processes whose current directory is inside the slot, so a hook that changed to another directory can overlap with the second run.
- A concurrent attempt, conflicting options or another clone fails without granting another slot. The options include `--no-fetch`, and the holder includes `TREEHOUSE_LEASE_HOLDER`, so keep both the same.
- After pool state is lost or corrupt, every new ID is refused while a recovered slot is quarantined. Run `treehouse status` once, which frees slots it can prove safe, and return the others by name.
- Use the same Treehouse version throughout. Older binaries can drop the request record when writing pool state. Without an ID, each call is still a separate acquisition.

#### Naming the worktree

`treehouse return` accepts the same worktree **name** `treehouse status` prints in its first column, and `treehouse lease` and `treehouse enter` already take - so what you read off `status` can be returned without transcribing a path:

```sh
treehouse status
# 1     leased       ~/.treehouse/myrepo-a1b2c3/1/myrepo  (held by agent-a)
# 3     available    ~/.treehouse/myrepo-a1b2c3/3/myrepo
treehouse return 1
```

A name is the slot's own identity and belongs to it for its whole lifetime; it is not a position in the listing, so it does not move when another slot is created or destroyed. Because a name means nothing outside the pool that issued it, it is resolved against the pool of the repository you are standing in - unlike a path, which finds its own pool and works from anywhere.

An argument is read as a path first and only then as a name, so every argument that resolves today keeps resolving to exactly the same worktree. An argument holding a path separator is a path and only a path: its failure keeps reporting the path diagnosis rather than a misleading "no worktree named".

Paths through a symlinked pool root and its physical location identify the same registered worktree. `return` and single-worktree `destroy` accept either spelling, while `status` keeps the path recorded in pool state. Changing only the root spelling does not create a second state entry or replace the existing lease. A state file written by an earlier release can record one worktree under both spellings; treehouse merges those entries each time it reads pool state. The most protective entry stays (a running `destroy`, then an ordinary lease, a recovered lease, a running `get`, and finally the oldest entry), along with every other entry that has a holder of its own (an ordinary lease, or a running `get` or `destroy`), so each session's `return` still clears only its own. The quarantine of an interrupted or failed acquisition counts as an ordinary lease here: it stays until it is returned by name. The remaining copies are dropped.

#### Returning everything at once

`treehouse return --all` returns every **held** worktree in the current repository's pool:

```sh
treehouse return --all
# 🌳 Returning 1 (leased) at ~/.treehouse/myrepo-a1b2c3/1/myrepo
# 🌳 Returning 2 (in-use) at ~/.treehouse/myrepo-a1b2c3/2/myrepo
# 🌳 Returned 2 of 2 held worktree(s); 0 skipped; 1 not held.
```

Held means somebody has the slot or it needs recovery: `leased`, `in-use`, `dirty`, `unverified`, `locked` with a Treehouse-owned `HEAD.lock`, and `you're here` when the slot is any of those underneath. Four kinds of slot are left alone. An `available` slot has nothing to return. A `damaged` slot's marker is missing, unreadable, or invalid, so neither the detach nor the reset a return performs can be judged safe. See [Destroying worktrees](#destroying-worktrees) for removal restrictions. And a slot reported `you're here` that is otherwise parked, clean and quiet is held by nobody: your own shell standing in it is the only reason `status` does not call it available, and `treehouse enter` is documented to leave pool state untouched, so `--all` must not reset it either. Last, an idle `locked` slot whose `HEAD.lock` is anonymous needs manual inspection, so `--all` skips it.

Naming an available slot or the slot you are standing in explicitly still returns it. A named return can clear a missing-marker slot's reservation without resetting files, but it does not repair the marker or make the slot reusable. Inspect and repair invalid markers before reuse or removal.

This target set is deliberately wider than the other bulk verbs. `prune` never touches a leased slot, and `destroy` removes one only when its exact path is named with `--include-leased`; `--all` clears leased and in-use slots. Those verbs delete a worktree, while a return keeps it in the pool, and reclaiming a whole pool whose agents are gone is what the verb is for. Terminate the agents first if they are still working.

Two outcomes are reported as **skipped**, count against neither the returns nor the failures, and leave the slot exactly as it was:

- **No longer the acquisition the listing saw.** `--all` lists the pool once and then works through it, so an earlier confirmation can hold the run open while a later slot changes state. Each release is pinned to the lease the listing saw: a slot that was leased is refused unless that same lease is still on it - whether it was handed to someone else or simply returned in the meantime - and a slot that was not leased is refused if it has been leased since. The report says only that the slot is no longer the acquisition the run listed, because the lease identity is all that was compared. That is also the whole guarantee: a slot handed to another plain `treehouse get` carries no lease to compare, so it is returned like any other in-use slot, which is what `--all` does to in-use slots by design.
- **Still quarantined.** `--all` skips recovered entries that the automatic safety check cannot free, and incomplete acquisitions. It checks again under the state lock at each release, before the dirty confirmation. See [Recovering missing pool state](#recovering-missing-pool-state) for inspection and named-return instructions.

Each worktree is returned exactly as naming it would be, including the confirmation before uncommitted changes are discarded. Declining one - or failing to return one - never stops the worktrees after it, and the summary names every slot that was left behind. `--all` takes no path or name, and cannot be combined with `--if-lease-id` or `--if-lease-holder`, which identify a single acquisition.

`treehouse return` exits 0 only when the worktree was actually returned:

| Exit | Meaning |
| ---- | ------- |
| `0`  | The worktree was returned and any lease on it was released |
| `1`  | The return failed: unmet lease conditions, process termination, or reset |
| `3`  | The worktree was not returned, and is exactly as it was found: it has uncommitted changes and cleaning was declined, or the confirmation could not be answered |
| `4`  | `--if-clean` only: the worktree was not returned, and it and its lease are exactly as they were found, because returning it would lose work or interrupt a process, or because it is a jj workspace (`unsupported`); stdout names the blocker |

`--all` reports the same statuses for the whole run: `0` when every held worktree was returned or skipped, `3` when the only thing that stopped a return was an abort, and `1` when any worktree failed. A skip is never a failure: nothing went wrong, so a retry would only report it again. A run in which every held slot was skipped still exits `0` and leaves the pool exactly as it was - nothing it set out to return was still there to return. A failure outranks an abort because the two need opposite responses - retry one, clean or `--force` the other.

`treehouse get` uses the same exit `3` when its subshell exits and leaves the worktree dirty, because it leaks the slot the same way: the worktree stays dirty, so a later `get` skips it and `prune` will not reclaim it. Exiting a `get` subshell while another session holds a durable lease on that slot is not this case and still exits 0, because a leased slot was never that session's to return.

Exit `3` is separate from `1` because the two need different handling. A failure is worth retrying; an unreturned dirty worktree stays unreturned until someone cleans it or passes `--force`, so a caller that retries on it will loop.

For retry-safe automation, condition the return on the identity from allocation or status:

```sh
treehouse return --force \
  --if-lease-id "$lease_id" \
  --if-lease-holder "$lease_holder" \
  "$path"
```

Treehouse compares supplied conditions while holding the pool state lock. A missing lease or mismatch exits nonzero before process termination, worktree reset, or state clearing. The same lock fences a matching return through the final clear, so the identity succeeds once and cannot release a later acquisition of the same path. `--if-lease-holder` is optional; use `--if-lease-id` for ABA protection when a holder may be reused.

For backward compatibility, `treehouse return <path>` without either condition keeps its original unconditional path-only behavior. Existing path-only scripts and `treehouse get --lease` stdout are unchanged.

A caller that must never discard work can add `--if-clean`:

```sh
blocker=$(treehouse return --if-lease-id "$lease_id" --if-clean "$path")
```

The return then refuses unless the worktree has no live process (the set `status` lists), no uncommitted changes (untracked files included, and tracked edits hidden by skip-worktree, assume-unchanged, or a submodule's ignore setting), no seeded file (see [Seeding gitignored files](#seeding-gitignored-files)) that differs from the file it was copied from or whose source is gone, and no commit that neither a remote-tracking ref nor the base branch it would be parked on contains. `--if-clean` supports Git worktrees only; jj workspaces are refused with `unsupported` (exit 4), unchanged. Treehouse records `HEAD` first and judges every check against that commit, after any lease condition matched and under the same pool lock as the reset, so a commit that lands after the caller's own checks is still seen. It changes nothing until every check has passed: it never prompts, never terminates processes, and never runs a checkout or its hooks. The reset then checks everything again immediately before it removes anything, and refuses if `HEAD` has moved. A process can still start in the final instant after the process check; that race cannot be fenced. For other refusals, the worktree, its checkout, and its lease are left exactly as found. Refusals exit `4`, and stdout is one word: `processes`, `dirty`, `unpushed`, or `unsupported`. Anything that cannot be verified refuses under the check it belongs to. `--if-clean` cannot be combined with `--force` or `--all`.

### Using treehouse from Claude Code / Codex

Treehouse works with any agent that runs in a directory you give it; no particular agent is required, and this integration is optional. The pieces are the ones above: `treehouse get --lease --json` to acquire, and a conditional `treehouse return` to release.

#### Claude Code worktree hooks

Claude Code can hand worktree creation to a command hook. Its `WorktreeCreate` hook receives JSON on stdin (including `cwd` and `name`) and must print the worktree path as the last line of stdout; `WorktreeRemove` receives `worktree_path`. See the [Claude Code hooks reference](https://code.claude.com/docs/en/hooks). The reference script below leases a treehouse worktree for each `WorktreeCreate` and returns it on `WorktreeRemove`. It needs `jq` and `shasum`.

```bash
#!/usr/bin/env bash
# Claude Code WorktreeCreate / WorktreeRemove hook backed by treehouse leases.
# Usage in settings: treehouse-worktree.sh create | treehouse-worktree.sh remove
set -euo pipefail

for tool in jq shasum; do
  command -v "$tool" >/dev/null || { echo "treehouse-worktree.sh needs $tool on PATH" >&2; exit 1; }
done

state_dir="${TREEHOUSE_HOOK_STATE:-${XDG_STATE_HOME:-$HOME/.local/state}/treehouse-claude-hook}"
mkdir -p "$state_dir"
input=$(cat)
record_for() { printf '%s/%s' "$state_dir" "$(printf '%s' "$1" | shasum -a 256 | cut -c1-32)"; }

case "${1:-}" in
create)
  cwd=$(jq -r '.cwd' <<<"$input")
  name=$(jq -r '.name' <<<"$input")
  # One holder per session or subagent, so leftovers are easy to find in `treehouse status`.
  owner=$(jq -r '.agent_id // .session_id // "session"' <<<"$input")
  holder="claude:${owner}:${name}"
  lease=$(cd "$cwd" && treehouse get --lease --lease-holder "$holder" --json </dev/null)
  path=$(jq -r '.path' <<<"$lease")
  jq -c '{path, lease_id, lease_holder}' <<<"$lease" >"$(record_for "$path")"
  echo "$path"
  ;;
remove)
  path=$(jq -r '.worktree_path' <<<"$input")
  record=$(record_for "$path")
  # Claim the record before returning: once the slot is back in the pool, a new create
  # for the same path writes a new record, which this removal must not delete.
  claimed="$record.removing.$$"
  mv "$record" "$claimed" 2>/dev/null || { echo "no treehouse lease recorded for $path" >&2; exit 1; }
  # Until the return succeeds, put the record back on any exit (a refused return, an error or
  # an interrupt) so the removal can be retried, unless a newer lease on this path has written
  # its own. ln never overwrites; mv -n covers filesystems without hard links. The claimed
  # copy is deleted only once a record exists under the original name.
  restore() {
    ln "$claimed" "$record" 2>/dev/null || mv -n "$claimed" "$record" 2>/dev/null || true
    if [ -e "$record" ]; then rm -f "$claimed"; fi
  }
  trap restore EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM
  lease_id=$(jq -r '.lease_id' "$claimed")
  holder=$(jq -r '.lease_holder' "$claimed")
  # --if-clean refuses (exit 4) rather than discard work; </dev/null keeps return from waiting on a prompt.
  treehouse return --if-lease-id "$lease_id" --if-lease-holder "$holder" --if-clean "$path" </dev/null >&2
  trap - EXIT
  rm -f "$claimed"
  ;;
*)
  echo "usage: $0 create|remove" >&2
  exit 2
  ;;
esac
```

Save it, for example as `~/.claude/hooks/treehouse-worktree.sh`, make it executable, and register it in your Claude Code settings:

```json
{
  "hooks": {
    "WorktreeCreate": [
      { "hooks": [{ "type": "command", "command": "~/.claude/hooks/treehouse-worktree.sh create" }] }
    ],
    "WorktreeRemove": [
      { "hooks": [{ "type": "command", "command": "~/.claude/hooks/treehouse-worktree.sh remove" }] }
    ]
  }
}
```

How the script uses treehouse:

- **One lease holder per worktree.** The holder is `claude:<agent or session id>:<name>`, so each session and each subagent gets its own label in `treehouse status`.
- **The lease ID is stored per path.** `WorktreeRemove` only receives the path, so `create` writes the `lease_id` and holder from `get --lease --json` to a small record file keyed by the path, and `remove` returns with `--if-lease-id` and `--if-lease-holder`. A path that has since been returned and leased by someone else is refused rather than released. Before returning, `remove` renames the record to a name of its own, so a `create` that leases the same path as soon as it is returned writes a new record that this removal cannot delete; if the return fails or the hook is interrupted, the record is put back so the removal can be retried, unless a newer one has taken its place. A hook that is killed outright leaves the record under its `.removing.<pid>` name; rename it back to retry.
- **Return never waits for input or discards work.** `remove` runs `treehouse return` with `</dev/null` and `--if-clean`. When the worktree still has uncommitted changes, unpushed commits, or a running process, the return exits `4`, prints the blocker, and leaves the worktree and its lease exactly as they were; Claude Code then reports that removal failed. Commit and push, or return it yourself when you are done with the work.

Because `treehouse return` keeps the worktree in the pool rather than deleting it, the directory still exists after a successful `remove`; the next `WorktreeCreate` can be handed the same warm slot. Claude Code does not process `.worktreeinclude` for a worktree a hook creates, but treehouse seeds from the same file itself (see [Seeding gitignored files](#seeding-gitignored-files)).

#### Leftover subagent leases

Claude Code keeps the worktrees it creates for subagents and does not run `WorktreeRemove` for them, so their leases stay until someone returns them. Treehouse does not expire or reclaim leases on its own; a lease is released only by `return`. The per-worktree holder makes leftovers easy to find and release by name:

```sh
treehouse status
# 2     leased       ~/.treehouse/myrepo-a1b2c3/2/myrepo  (detached)  (held by claude:agent-7:sub-1)

# List every Claude Code lease with its path:
treehouse status --json | jq -r '.[] | select(.lease_holder | startswith("claude:")) | "\(.lease_holder)\t\(.path)"'

# Release one, only if it is still that holder's lease and nothing would be lost:
treehouse return --if-lease-holder claude:agent-7:sub-1 --if-clean ~/.treehouse/myrepo-a1b2c3/2/myrepo </dev/null
```

#### Codex and other agents

Agents without a worktree hook can call the same commands from their own shell, or from a wrapper that starts them: acquire with `treehouse get --lease --lease-holder <label> --json`, keep the `lease_id`, start the agent in the returned `path`, and release with `treehouse return --if-lease-id <id> --if-clean <path> </dev/null`. Agent shell tools such as `codex exec` can run commands with stdin attached to a pipe that is never written, and a `return` that has to ask about a dirty worktree would wait on it, so always pass `</dev/null` or `--if-clean` from those shells.

### Recovering interrupted Git resets

A killed `get` or `return` can leave `HEAD.lock` in a Git worktree's metadata directory. `status` reports an otherwise idle slot as `locked` and includes the lock diagnostic as `lock_error` in JSON; leased slots keep their lease status and also report the lock.

On Git's files ref storage, Treehouse records ownership of new reset locks with a hard-link witness and holds an OS lock across the reset. A later `get` or `return` recovers the lock only when the witness matches, the OS lock can be acquired, and no unprotected worktree process remains. Recovery does not override dirtiness, ancestry, or lease checks. Status reports the lock without removing it.

Anonymous locks, including those left by older Treehouse versions or Git itself, require manual inspection. The diagnostic names the exact lock: confirm that no Git or Treehouse operation owns it before removing it manually, then retry the command. `return --force` does not bypass this ownership check. It does terminate the processes that block recovery of a Treehouse-owned lock: when a plain `return` refuses because worktree processes are running, run `treehouse return --force <slot>`. `return --all` targets idle slots with a Treehouse-owned lock and skips idle slots with an anonymous lock. Filesystems without hard-link support retain the anonymous lock protocol and require the same manual recovery after an interrupted reset.

Do not remove Treehouse's reset guard or witness files while an operation may be running; they are the ownership proof used for safe recovery.

### Recovering missing pool state

Treehouse writes `treehouse-state.json` atomically, so a crash mid-write should leave the previous state file intact.
If an existing state file is empty, truncated, or otherwise invalid, commands do not fail just because the JSON cannot be parsed.
They print a warning and rebuild the pool entries from worktree directories still on disk.
Commands also restore an on-disk worktree that is missing from an otherwise valid state file.
Every restored entry is marked `leased` because treehouse cannot know whether it was idle, in-use, or durably leased.
Both routes scan the pool directory, so a worktree that `worktree_path` placed outside it is not rebuilt — see [Worktree path](#worktree-path) for how to remove one.

New acquisitions are recorded as `quarantined: acquisition state incomplete` before checkout starts. An interrupted acquisition keeps that reservation, even when its seeded-file inventory is unknown. It is never freed automatically or by `return --all`. A strict `post_create` hook that is still running shows this status too, as does any `post_create` hook of a `--request-id` acquisition. If the interrupted acquisition had a request ID, [retry it](#retrying-a-lease) first. If status reports `damaged`, inspect and repair its marker first. Otherwise, inspect the work and return it by name, or follow the [removal restrictions](#destroying-worktrees). Ignored files seeded before the interruption may remain after return because their inventory is unknown.

A linked Git worktree whose registration does not point back to its own `.git` is reported as damaged and is never read or reset through that registration.
See [Destroying worktrees](#destroying-worktrees) for removal restrictions on damaged slots.

Run `treehouse status` to inspect recovered entries.
State from 3.0 or later whose pool-local `treehouse-state.key` is missing, or whose seed inventory fails to verify, is handled the same way, and so is any state beside an invalid key.
State from a release before 3.0 is the exception: it never seeded ignored files, so treehouse adopts it as is.
treehouse 3.0.0 got that wrong and quarantined every entry of pre-3.0 state as recovered; those entries read like any other recovered entry, because nothing left in the state file can tell a slot that was idle from one that was durably leased.
Unversioned state is adopted the same way when a still-running 2.x binary rewrites it after 3.0 has already run in the pool, for example when an agent session outlives the upgrade.
This is a known limitation: such a rewrite drops the record of ignored files that 3.0 seeded from `.worktreeinclude`, so a later reset of that slot does not remove them and they stay in it when the slot is reused.

Treehouse 3.0.2 automatically frees a recovered Git slot on the next command that examines pool state only when it proves no process is using it, tracked files are unchanged, and HEAD is contained in a remote-tracking ref or the slot's base branch. On Unix, untracked files do not block recovery: treehouse moves them, without deleting them, into that slot's fixed backup folder before freeing the slot. The folder sits beside the pool, in the treehouse root, and is named `treehouse-recovered-backup-<pool>-<slot>`: slot `1` of the pool `~/.treehouse/myrepo-a1b2c3` is backed up to `~/.treehouse/treehouse-recovered-backup-myrepo-a1b2c3-1`. Treehouse keeps that folder owner-only (`0700`), tightening an existing folder you own; it refuses to move files into the folder if it belongs to another user, cannot be tightened, or it or a destination folder inside it is a symlink, and keeps the slot leased instead. On Windows, where a new folder inherits its parent's access rules, treehouse never moves untracked files: a recovered slot with untracked files stays leased. Preserve them and return the slot by name, or remove them and let the next pool command recheck it; a recovered slot without untracked files can still be freed automatically. A retry after a failed move reuses the same folder and never overwrites a file already there (a name taken by an earlier attempt gets a numeric suffix such as `notes.txt.1`). While the folder holds anything, `treehouse status` shows it next to the slot. Keep and inspect that backup folder; it is never automatically removed.

Recovered jj slots cannot be automatically verified and stay leased until returned by name. Any slot that fails a check stays leased. `treehouse status` reports the specific reason. Damaged slots require marker inspection and repair before reuse; review the removal restrictions before deleting them. Other recovered slots can be returned by name after their active processes, tracked edits, or unpushed work have been inspected and resolved. `treehouse return --all` continues to skip slots that remain recovered after the automatic check. For removal, see [Destroying worktrees](#destroying-worktrees); bulk `destroy --all` and prune leave recovered entries alone.

Recovery cannot reconstruct the inventory of ignored files treehouse seeded into the worktree. Such files are not included in the untracked-file backup and can remain in the slot when it is reused; inspect and preserve any seeded ignored files yourself before returning or reusing a recovered slot. This known limitation is unchanged.

### Pruning stale worktrees and orphans

`treehouse prune` is a dry run by default.
By default, it lists stale idle managed worktrees that would be deleted and shows the reclaimable disk space.
Pass `treehouse prune --yes` to delete those worktrees.

By default, prune only inspects the current repository's pool and must be run inside a repository.
Pass `treehouse prune --all` or `treehouse prune --global` to inspect every managed pool under the user-level treehouse root from any directory.
Global prune reads the user-level config and hooks.
Both forms derive each worktree's owning repository from its own version-control metadata, then fetch and check merge safety against that repository, so a pool shared by two clones of the same remote is pruned from either clone.
Without `--prune-orphans`, pass `treehouse prune --all --yes` to delete only the globally safe stale candidates.

Prune ignores worktrees that are currently in use, leased, or reserved by another lifecycle operation.
It skips idle worktrees that are unsafe to remove and prints the skip reason, such as uncommitted tracked or untracked changes, or an unlanded HEAD commit (see [Base branch](#base-branch) for the merge rule).
Skip output is grouped by reason so large global sweeps stay scannable.
Before it deregisters or deletes anything, prune also walks each candidate without following symlinks and skips the slot as `removal blocked` when a directory in it lacks owner write or search permission, belongs to another user, or cannot be inspected (a build tool's read-only output directory, say), naming the path relative to the worktree. The directory the slot is removed from must grant write and search access, which a shared directory such as `/tmp` does, and is named by absolute path. The dry run reports the same skip, and the slot, its registration and its contents stay untouched. The ownership and permission checks do not apply on Windows or to the superuser.
When `origin` exists, prune fetches it and checks the current remote default branch tracking ref first.
Without `origin`, prune checks the local default branch ref first.
If `origin` cannot be reached, prune reports `origin unreachable (cannot verify)` and leaves the worktree untouched, even when `--prune-orphans` is set.
If a linked worktree points at a missing backing repository, prune reports `orphaned (backing repository missing)`.
Plain `treehouse prune` and `treehouse prune --all` never delete those orphans.
Pass `--prune-orphans` to include true backing-repository-missing orphans in the dry run, then add `--yes` to delete them.
Treehouse cannot verify orphan contents after the backing version-control metadata is gone, so each orphan candidate is marked `content could not be verified`.
Use `--verbose` to show the underlying version-control diagnostic details for skipped worktrees.

### Destroying worktrees

`treehouse destroy` is the deliberate tool for removing a worktree even though it still has unlanded work, but it is safe by default and holds itself to the same bar as `prune`.

Targets are narrow and explicit:

- `treehouse destroy <worktree-path>` targets exactly one worktree.
- `treehouse destroy <pool-path> --all` targets worktrees in THAT pool only. The pool path can be the pool directory, a worktree inside it, or the repository (`.` works from inside a repo).

Like prune, destroy judges and removes each worktree through its own owning repository, so either clone sharing a pool can destroy the other clone's worktrees.

There is no cross-pool or global destroy: `--all` without a pool path is an error, so a stray command can never reach beyond the pool you named.

Destroy is a dry run by default.
It prints a risk-revealing preview - one or more status labels (`[disposable]`, `[leased]`, `[in-use:<pid>]`, `[unmerged]`, `[dirty]`, `[unverified]`, `[damaged]`, or a comma-separated combination such as `[leased,dirty]`), the path, and the size of each target - and removes nothing.
Pass `--yes` to execute.
It never prints a blind "all worktrees destroyed"; the summary always reports exactly what was destroyed and what was skipped.

A bare `treehouse destroy <pool> --all --yes` removes only the genuinely disposable set (merged, clean, idle, unleased - the same set `prune` would take) and SKIPS everything else, reporting the reason and any applicable opt-in flags.
Each removable risky class is its own opt-in, so removing risky worktrees can never be a reflexive `--yes`:

- `--include-unlanded` also removes worktrees with uncommitted changes, a HEAD not merged into the default branch, or contents treehouse cannot verify, such as a missing backing repository (irreversible data loss).
- `--include-in-use` also removes worktrees with a running process or owner reservation; their processes are terminated cleanly first and their pids are shown in the preview.
- `--include-leased` also removes a leased worktree, but only when you name the exact worktree path. Leased worktrees are NEVER removed by `--all`; combining `--include-leased` with `--all` is rejected.

Destroy refuses a present but invalid marker as `[damaged]`, even with all `--include-*` flags. Inspect and repair the marker before retrying. A genuinely absent marker and a proven missing backing repository remain `[unverified]` and require `--include-unlanded`, plus any flags for other reported risks.

A single named worktree that is skipped for lack of a flag makes the command exit non-zero, so scripts notice that nothing happened.
Bulk `--all` skips are normal and exit zero; inspect the summary to see what remains.

#### Migrating from `--force`

The old blunt `treehouse destroy --force` flag has been removed.
It overrode every protection at once - in-use, unmerged, dirty, and leased - which is what made it dangerous.
Replace it with the specific `--include-*` flag(s) for the risk you actually intend to override, plus `--yes`:

| Old | New |
| --- | --- |
| `treehouse destroy <path> --force` | `treehouse destroy <path> --yes` (add `--include-unlanded` / `--include-in-use` / `--include-leased` as needed) |
| `treehouse destroy --all --force` | `treehouse destroy <pool> --all --yes` (add `--include-unlanded` for dirty, unmerged, or unverified targets, and `--include-in-use` for in-use targets; leased homes are never included) |

## Configuration

Create a repo config file with `treehouse init`, or add one manually:

**Repo-level:** `treehouse.toml` in the repository root

**User-level:** `~/.config/treehouse/config.toml`

```toml
# Maximum number of worktrees in the pool
max_trees = 16

# Optional worktree root directory.
# Empty uses $HOME/.treehouse.
# Relative paths are resolved from the repo root for repo-scoped commands.
# Use "." to keep the pool inside the project (see "In-project storage" below).
# Use an absolute user-level root for treehouse prune --all.
# root = "$HOME/worktrees"

# Optional base branch worktrees are cut from.
# Unset infers it from the repository (see "Base branch" below).
# base_branch = "develop"

# Optional unique worktree directory names.
# Names new slots <repo>-<slot> instead of <repo> (see "Unique worktree
# directory names" below).
# unique_leaf = true
# Optional path for newly created worktrees.
# Unset uses {pool}/{slot}/{repo} (see "Worktree path" below).
# worktree_path = "{repo_parent}/{repo}-{slot}"

# Optional tracked-file sharing (see "APFS copy-on-write sharing" above).
# apfs_sharing = "fresh"

# Optional version-control backend. Git is the default everywhere; set "jj"
# to opt in to the experimental Jujutsu backend
# (see "Version-control backend" below).
# vcs = "jj"
```

The repo-level config takes precedence for repo-safe settings.
`treehouse prune --all` can run without a repository, so it uses only the user-level config and does not read per-repo `treehouse.toml` files while sweeping.
If no config is found, the default pool size is 16.

`treehouse status` prints a `pool  N/MAX worktrees  (max_trees from <source>)` line above the table: `N` counts every slot listed below, `MAX` is the effective `max_trees`, and the source is the repo-level `treehouse.toml`, the user-level `config.toml`, or the built-in default. There is no flag or environment override for `max_trees`. At `N = MAX` the line adds how to raise the limit, naming the config file treehouse already reads (the repo-level file if it exists, else the user-level file, else a new repo-level `treehouse.toml`), and a `treehouse get` that cannot reuse a slot fails with the same source and advice after its usual message. `status --json` is unchanged.

### Base branch

By default Treehouse infers the branch worktrees are cut from: `origin/HEAD`, then the checked-out branch, then `init.defaultBranch`.
That inference is invisible and can drift — `origin/HEAD` is only set at clone time, and some clones never have it at all.

Set it explicitly for the whole pool:

```toml
base_branch = "develop"
```

or for a single acquisition:

```sh
treehouse get --base develop
treehouse get --lease --base release/2.x --json
```

`--base` wins over `base_branch`, and both are opt-in: with neither set, the inference is unchanged.

A few things worth knowing:

- **Worktrees stay in detached HEAD by default.** `--base` selects only the starting commit; it does not itself create or check out a branch. Add `-b <name>` / `--branch <name>` to create and check out a new local Git branch at that commit, including with `get --lease` for non-interactive use. `--branch` does not change base selection; existing or invalid branch names fail instead of selecting another name or commit. The jj backend rejects `--branch`.
- **Returning a worktree leaves its named branch intact.** `treehouse return` detaches and resets the slot for reuse; it does not delete the branch.
- **Failed branch checkout keeps the branch and worktree.** If Git creates the branch but checkout fails or a checkout hook moves it away from the acquired commit, `get` fails without handing off the slot. Treehouse quarantines the worktree for inspection, preserving files the hook may have written; the slot remains unavailable until you resolve it. The branch is also left in place because another worktree may have checked it out. If a checkout hook exits nonzero but leaves the requested branch at the acquired commit, acquisition succeeds and its diagnostic goes to stderr, not `--lease` stdout.
- **A concurrent branch-name collision can leave a slot quarantined.** Known collisions fail before a slot is reset or created. If the name is taken after that check and a reference-transaction hook could have written files, or the new worktree contains files beyond Treehouse's known seed copies, Treehouse preserves the worktree for inspection rather than deleting its contents. A post-checkout hook alone does not cause quarantine when checkout never ran.
- **Base branch names only.** For `--base`, use `develop`, not `origin/develop`, a tag, or a commit SHA. Whichever of `develop` and `origin/develop` is further ahead wins, preferring `origin` when they have diverged — exactly how the inferred default behaves. A tag sharing a branch's name never wins: refs are resolved fully qualified.
- **It fails closed.** A base that resolves to neither a local branch nor `origin/<branch>` is an error; Treehouse never falls back to the inferred default, which would hand you a worktree cut from the wrong branch and report success. `treehouse status` shows the resolved base, and flags a configured one it cannot resolve.
- **Returned worktrees are parked on the base they were cut from**, so the pool keeps recycling. `base_branch` wins when it is set; otherwise a slot acquired with `--base` is parked back on that branch. A slot parked elsewhere could not be reused whenever the base is not a descendant of it. Prune and destroy also accept a clean slot whose HEAD is merged into its recorded explicit base even when it is not merged into the default branch; slots without an explicit base must pass the default-branch check.
- **Existing pools migrate on their own.** A slot is recycled onto a newly requested base as long as it carries nothing beyond the base it was cut from; the two bases need no ancestry relation, so a `develop` slot rejoins a plain `treehouse get` and vice versa. A slot holding commits the new base does not contain is still refused, as always.
- **Git backend only for now.** Under the jj backend an explicit base fails with a clear error rather than silently using the default bookmark.

### Unique worktree directory names

Every pool slot lives at `<pool>/<slot>/<repo>`, so the directory a worktree is checked out in is named after the repository and is the **same for every slot**:

```
~/.treehouse/myproject-a1b2c3/1/myproject
~/.treehouse/myproject-a1b2c3/2/myproject
```

The parent directory (`1`, `2`) already distinguishes them, but tooling that derives per-checkout identity from the *last* path segment cannot see it — a test-harness database name, a Compose project name, a cache key. Two agents working in two slots collide on one identity.

Opt in to a leaf that is unique within the pool:

```sh
treehouse get --unique-leaf
export TREEHOUSE_UNIQUE_LEAF=1   # for a shell session
```

or for the whole pool in `treehouse.toml`:

```toml
unique_leaf = true
```

```
~/.treehouse/myproject-a1b2c3/1/myproject-1
~/.treehouse/myproject-a1b2c3/2/myproject-2
```

The resolved value follows the same precedence as `--root` (highest first):

1. The `--unique-leaf` flag (`--unique-leaf=false` turns it off for one acquisition)
2. The `TREEHOUSE_UNIQUE_LEAF` environment variable
3. `unique_leaf` in the repo-level `treehouse.toml`
4. `unique_leaf` in the user-level `~/.config/treehouse/config.toml`
5. The default, off

A few things worth knowing:

- **It is off by default**, and with it off nothing about the layout changes.
- **It only names slots treehouse creates from now on.** A worktree already in the pool keeps the path recorded in pool state: turning the option on never moves, renames, or invalidates one. To convert an existing pool, `treehouse destroy` its slots and re-acquire.
- **The name is stable.** The slot number is part of the leaf, so a slot recycled by a later `get` hands back the same path it had before.
- **Both layouts coexist in one pool.** Status, prune, destroy, and lease handling read paths from pool state and never assume the leaf, so slots created before and after the opt-in live side by side.

### Worktree path

New pool slots are created at `{pool}/{slot}/{repo}`, for example `~/.treehouse/myapp-a1b2c3/1/myapp`.
Some tooling only works when a checkout sits at a particular location relative to something else — build systems that find a project root by walking up a fixed number of directories from the package directory are the common case, and a pool three levels deeper silently resolves the wrong root.

Set `worktree_path` to place new slots yourself:

```toml
# worktrees become siblings of the repository: <parent>/myapp-1, <parent>/myapp-2
worktree_path = "{repo_parent}/{repo}-{slot}"
```

or for a single acquisition:

```sh
treehouse get --lease --worktree-path '{repo_parent}/{repo}-{slot}'
```

or for every acquisition in one shell session:

```sh
export TREEHOUSE_WORKTREE_PATH='{repo_parent}/{repo}-{slot}'
```

| Placeholder | Expands to |
|---|---|
| `{slot}` | The slot name (`1`, `2`, …). **Required** — without it every slot resolves to one directory. |
| `{repo}` | The repository directory's name |
| `{repo_parent}` | The directory holding the repository |
| `{pool}` | This repository's pool directory |

One of `{pool}` or `{repo}` is also required, because slot names are allocated per pool: a user-level `$HOME/trees/{slot}` would send the first slot of *every* repository to `$HOME/trees/1`. `{repo_parent}` does not count — two repositories side by side expand it to the same directory, so `{repo_parent}/{slot}` collides exactly the same way. It stays available as a placeholder; it just has to be paired, as in `{repo_parent}/{repo}-{slot}`.
The template must resolve to an absolute path, so anchor it on `{pool}`, `{repo_parent}`, or an absolute prefix of your own: a bare `{repo}-{slot}` is rejected rather than resolved against whichever directory you happened to run `get` from.

`$VAR` and `${VAR}` expand as well, exactly like `root`, and they expand *before* the placeholders are read — so `${HOME}/trees/{repo}-{slot}` works, and `${slot}` is an environment variable rather than the slot placeholder.
A variable the environment leaves empty is an error rather than an empty path segment, because dropping a directory would place worktrees somewhere the template does not name, and differently depending on whether the invoking shell, cron job, or CI runner exports it. `${}` and a `${` with no closing brace are errors for the same reason. A value that ends in a separator is fine — path cleaning collapses the doubled separator and the worktree lands where the template names.
The resolved value follows the same precedence as `--root` (highest first): the `--worktree-path` flag, the `TREEHOUSE_WORKTREE_PATH` environment variable, `worktree_path` in the repo-level `treehouse.toml`, then in the user-level config.

A few things worth knowing:

- **It is off by default.** With nothing set, the layout is unchanged.
- **It supersedes [`unique_leaf`](#unique-worktree-directory-names).** A template names every segment of the path, including the leaf, so there is nothing left for `unique_leaf` to rename; write `{repo}-{slot}` in the template for the same effect. Setting both warns once on stderr rather than silently picking one.
- **It applies only to slots created from now on.** Worktrees already in the pool keep the path recorded in state — nothing is moved, renamed, or invalidated — so both layouts coexist in a pool until the old slots are destroyed and re-acquired. Recycling, leases, `status`, `return`, `prune`, and `destroy` all key off the recorded path, so they behave the same wherever a slot lives.
- **A template that would corrupt the pool is rejected before anything is created**: a missing `{slot}` or repository-scoping placeholder, a misspelled placeholder, a template that resolves to the same directory for every slot (path cleaning cancels `..` against the segment before it, so `{slot}/../shared` would send every slot to one directory; a `..` that only walks up inside a variable's value is fine), a path that is or contains the repository or the pool directory, and a path inside the repository working tree (where the worktree would show up as untracked content). Inside the pool directory a template must stay at `{pool}/{slot}/<name>`, because that is the depth pool-state recovery scans, and it must be spelled through the pool directory itself rather than through a symlink into it, so pool state and recovery name that worktree the same way. A path inside *another* repository's pool directory is rejected too: that pool's recovery would register the worktree as a slot of its own, which consumes one of its slots for good and leaves the owning repository unable to return it. A worktree beside the pools, under the Treehouse root, is fine — the root holds pools without being one. Placement is judged on canonicalized paths, so a symlink pointing back into the repository or the pool is caught rather than followed. Every one of these checks runs on every `get`, including the acquisitions that recycle a slot and so never use the template, so what a template is rejected for never depends on how full the pool is.
- **An existing directory is never adopted, and never wedges the pool.** `{repo}` alone still collides between two repositories that share a directory name, and no template can rule every collision out, so a templated path that already exists is never quietly turned into a second pool's worktree. `get` warns on stderr, skips that slot name and tries the next one instead, up to `max_trees` candidates, so a stray directory — which is what a lost state file leaves behind, since recovery only scans the pool directory — costs a slot name rather than every acquisition. It skips a path that overlaps one reserved for a `--request-id` acquisition the same way, even if that directory does not exist yet. Only when every candidate path is occupied does `get` fail; it names them, says treehouse never adopts an existing directory, and points at `git worktree list` and [Recovering missing pool state](#recovering-missing-pool-state) so you can decide what the occupants are, rather than prescribing a command whose preconditions it cannot check. The built-in layout does not skip: `get` removes an empty leftover directory at the next slot path (what an interrupted `get` can leave) and creates the worktree there, but fails and names the path when the directory is not empty or is not an ordinary directory, and never deletes its files.
- **Only the worktree is deleted.** Under the built-in layout `prune` and `destroy` also remove the numbered slot directory, which exists solely to hold the worktree. A worktree placed elsewhere has a parent Treehouse does not own, so its parent is left alone.
- **Recovering a lost state file is pool-local.** `ReadState` reconstructs missing entries by scanning the pool directory, so worktrees placed outside it cannot be recovered that way; the pool keeps working — later `get`s skip the names those worktrees occupy — but remove such a worktree with `git worktree remove` (or `jj workspace forget`) to get its slot name back.
- **Under the jj backend, seeding leaves an empty directory behind.** With a `.worktreeinclude` manifest, a worktree placed outside the pool leaves an empty hidden `.treehouse-jj-seed-auth` directory in the parent the template chose. Its entries are removed with the worktree; the directory itself stays, because removing it safely would need a lock across every pool that shares that parent.

### Version-control backend (git or Jujutsu)

Treehouse works in git and [Jujutsu (jj)](https://github.com/jj-vcs/jj) repositories.
**The jj backend is experimental**: it is newer than the git backend and has seen far less production use, so treat it accordingly and report issues.
In a jj repository, pooled worktrees are [jj workspaces](https://jj-vcs.github.io/jj/latest/working-copy/#workspaces) instead of git worktrees; the pool, lease, and safety machinery is identical.

Git is the default backend everywhere, including in colocated repositories (both `.jj` and `.git`) and `.jj`-only repositories.
Opt in to the jj backend with `vcs = "jj"`, resolved in this precedence (highest first): the `TREEHOUSE_VCS` environment variable, the repo-level `treehouse.toml`, the user-level `~/.config/treehouse/config.toml`.
The jj opt-in only applies where a `.jj` directory actually exists; in a plain git repository it is silently ignored and git is used, so a shell-wide `TREEHOUSE_VCS=jj` never breaks git-only repositories.
A `vcs` value other than `"git"` or `"jj"` (e.g. `"Jujutsu"`) is ignored the same way, but warns once on stderr naming the value and where it came from, so a typo keeps commands working without silently leaving you on the wrong backend.
Pooled jj workspaces inherit the opt-in from their main repository root, so an untracked `treehouse.toml` there is enough.

The backend is resolved on every command, and existing pool slots keep the flavor they were created with: changing the opt-in does not convert worktrees already in the pool.
`destroy` and `prune` handle each slot by its own flavor (its `.git` or `.jj` marker), so a git worktree is still cleanly deregistered from git even after opting the repository into jj, and vice versa.
A slot whose marker is missing entirely is never reused, reset, or detached. `treehouse status` reports it as `damaged` even when you are standing in it. A named return only clears its reservation and does not repair the marker. [`return --all` leaves it alone](#returning-everything-at-once), `treehouse lease` still protects it but reports an empty `base_branch`, and `prune` reports it as unverifiable. Inspect the marker before reuse or removal. [Removal restrictions](#destroying-worktrees) distinguish a genuinely absent marker from an invalid registration, which remains protected regardless of include flags.
`treehouse get` is flavor-aware too: it only reuses slots matching the backend the repository currently selects, and creates new slots with that backend, so a caller who opted in to jj is never handed a git worktree (or vice versa).
Old-flavor slots stay in the pool untouched — `treehouse status` marks them and they count toward `max_trees` — until you migrate them: `treehouse destroy` the old slots and re-acquire with `treehouse get`.

jj-backend notes:

- Pooled worktrees are jj workspaces and are created without colocation, whatever `git.colocate` says: they contain `.jj` but no `.git`, so run jj commands (not git) inside them. A pooled workspace that does have a `.git` beside `.jj` (from `jj git colocation enable`, or made by an older treehouse with jj 0.46 or later) is still handled as a jj workspace.
- A worktree is considered dirty when its working-copy commit `@` is non-empty or has a description.
- Resets abandon only the working-copy commit and are recoverable with `jj op restore`.
- Merge detection uses ancestry; squash-merged work is treated as unmerged, so lifecycle commands err on the side of keeping it.
- The default branch resolves to the `main`/`master`/`trunk` bookmark, preferring origin.
- A pooled jj workspace whose backing repository was deleted is classified as an orphan just like a git worktree: `prune` reports it, and `prune --prune-orphans --yes` reclaims it.

### Worktree root

The worktree root can also be set without a config file, and the resolved value follows this precedence (highest first):

1. The `--root` flag (e.g. `treehouse get --root .`)
2. The `TREEHOUSE_ROOT` environment variable
3. `root` in the repo-level `treehouse.toml`
4. `root` in the user-level `~/.config/treehouse/config.toml`
5. The default, `~/.treehouse`

A relative value (including `.`) is resolved from the repo root, exactly like a relative `root` in config; `treehouse` is always appended, so `--root .` places the pool at `<repo>/.treehouse/`.

### In-project storage

By default the pool lives in the global `~/.treehouse` store. Set the root to `.` to keep it **inside the project** instead:

```sh
treehouse get --root .          # one-off
export TREEHOUSE_ROOT=.         # for a shell session
```

or commit it for the whole repo in `treehouse.toml`:

```toml
root = "."
```

This is **opt-in**; the default global store is unchanged. In-project mode:

- Places the pool at `<repo>/.treehouse/`, so worktrees sit next to the code and are **removed with the project** (`rm -rf <repo>` leaves no global orphan).
- Git-ignores the pool directory automatically, so it stays out of `git add`.
- Is not reached by `treehouse prune --all`, which only sweeps the global root; in-project pools are removed with the project instead.

### Hooks

You can run commands automatically at worktree lifecycle points by adding a `[hooks]` section to the user-level config at `~/.config/treehouse/config.toml`.
Hooks in repo-level `treehouse.toml` are ignored for safety, so that running treehouse in an untrusted clone cannot execute checked-in shell.
During a command, treehouse warns once per repo-level `treehouse.toml` on stderr, naming the file and any ignored keys declared under `[hooks]` rather than dropping them silently.
`treehouse destroy` always reads `pre_destroy` from the user-level config because it can target a pool by path.

```toml
[hooks]
post_create = ["./scripts/setup-venv.sh"]
pre_destroy = ["./scripts/teardown.sh"]
# fail_on_error = true   # a failing post_create command fails `get`
```

- `post_create` runs after a worktree is provisioned or reset and right before `treehouse get` hands it to you.
  For `treehouse get --lease`, stdout from `post_create` is routed to stderr so stdout remains the leased path.
- `pre_destroy` runs before a worktree is removed by `treehouse destroy <path> --yes`, `treehouse destroy <pool> --all --yes`, or prune deletion commands such as `treehouse prune --yes` and `treehouse prune --prune-orphans --yes`.

Commands in each list run sequentially in the worktree directory, via the OS shell (`/bin/sh -c` on Linux/macOS, `%COMSPEC% /c` on Windows).
By default, if a command exits non-zero, treehouse logs the command, exit code, and stderr, then continues with the remaining commands, and the overall `get`, `destroy`, or `prune` operation does not fail. Strict mode changes this for `get`.

Set `fail_on_error = true` under `[hooks]` in the user-level config when a half-provisioned worktree must not be handed out. It is off by default, applies only to `post_create` (never `pre_destroy`), and a repo-level `treehouse.toml` cannot turn it on or off. In strict mode, the first `post_create` command that exits non-zero:

- stops the remaining `post_create` commands;
- makes `get` (with or without `--lease`) exit non-zero and name the failed command, with no subshell, lease, or path on stdout;
- leaves the slot quarantined as an incomplete acquisition, with everything in it kept for inspection;
- prints a `treehouse return --if-lease-id <id> <path>` command tied to this acquisition's lease ID, so it refuses a slot that has since been given to someone else. The command repeats `--root` if you passed it to `get`, and adds `--if-lease-holder` for a `--request-id` acquisition. `status --json` shows that `lease_id` although the slot was never granted.

A strict hook that is still running shows the same `quarantined: acquisition state incomplete` status, so make sure no `get` is still setting the slot up before returning it with a plain `treehouse return <path>`, which is unconditional. Interrupting `get` (Ctrl-C) during a strict hook prints no path, and the slot stays held until you return it by name.

A later `get` uses another slot, unless it repeats the same `--request-id`, which [reruns the hooks in this one](#retrying-a-lease). Quarantined slots count toward `max_trees`, so inspect each one and release it with the printed command. Returning cleans the worktree but can leave ignored files (such as a half-installed `node_modules`), so hooks must cope with rerunning. With `-b/--branch`, the new branch remains after the failure, so pick another name, or return the slot and then delete the branch before retrying.

## Development

```sh
make build          # Build the binary
make test           # Run tests
make lint           # Run gofmt + go vet
make dist           # Cross-compile for all platforms
make install        # Install to $GOPATH/bin or /usr/local/bin
make clean          # Remove build artifacts
```
