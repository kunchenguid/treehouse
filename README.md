<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">Manage worktrees without managing worktrees.</h3>

<p align="center"><strong>English</strong> · <a href="README.ar.md">العربية</a> · <a href="README.de.md">Deutsch</a> · <a href="README.es.md">Español</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.ru.md">Русский</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="treehouse demo" width="800" />
</p>

Give each of your agents its own copy of the repo, ready at once.

A new worktree for every agent session starts with no installed dependencies and a cold build cache.
Treehouse keeps a pool of worktrees and hands them out again, so your agents start warm and never step on each other.

## Install

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows: `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [Nix, Go and source](docs/install.md)

## Use

```sh
$ cd myproject
$ treehouse get -b my-task # enter a worktree on a new branch
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # run any agent, make changes, push your branch

$ exit                         # hand it back
🌳 Worktree returned to pool.
```

Or tell the agent you already run:

```text
Install treehouse from https://github.com/kunchenguid/treehouse, then give each agent you start in this repository its own worktree with `treehouse get --lease`, and return it when that agent is done.
```

For a script that needs a path and no subshell:

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

For a Git job that may lose the response, choose a unique ID before the first
attempt and run `treehouse get --lease --request-id "$job_id" --json`. Repeat
the same command to recover the same path and lease ID until return. Interrupted
setup hooks may run again. If a retry cannot prove that it is safe, for example
because the first attempt was killed while Git was writing files, it stops, the
slot stays reserved and a person may need to check and return it. See [retrying a lease](docs/reference.md#retrying-a-lease).

## What you get

- **Ready at once** - dependencies and build cache are still there from last time.
- **No collisions** - a worktree in use is never handed to someone else.
- **Your local files come along** - commit [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files) to list Git-ignored files, such as `.env`, to copy into the worktree.
- **Nothing running in the background** - no daemon, only a command. Git by default, Jujutsu experimentally.

## What it will not do

- Hand out a worktree that still has uncommitted or unmerged work, or that belongs to another clone.
- Throw away uncommitted tracked changes or untracked, non-ignored files without asking. Commit and push before you `exit`: a returned worktree is reset. Save edits to seeded files elsewhere; Treehouse removes those copies without asking.
- Delete anything on `treehouse prune` until you add `--yes`.

## Docs

- [Reference](docs/reference.md) - every command, flag and setting
- [Recovering missing pool state](docs/reference.md#recovering-missing-pool-state)
- [APFS copy-on-write sharing](docs/reference.md#apfs-copy-on-write-sharing)
- [Settings file](treehouse.toml.example)
- [How it works, and why](docs/design.md)

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md)

## Star history

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
