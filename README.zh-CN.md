<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">使用工作树，不用操心管理。</h3>

<p align="center"><a href="README.md">English</a> · <a href="README.ar.md">العربية</a> · <a href="README.de.md">Deutsch</a> · <a href="README.es.md">Español</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.ru.md">Русский</a> · <a href="README.vi.md">Tiếng Việt</a> · <strong>简体中文</strong> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="Treehouse 演示" width="800" />
</p>

给每个智能体一份独立的仓库副本，拿到就能用。

每次启动智能体都新建工作树，意味着依赖尚未安装，构建缓存也是空的。
Treehouse 维护一个工作树池，回收并重新分配工作树。这样，智能体可以在准备好的环境中启动，也不会相互干扰。

## 安装

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows： `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [通过 Nix、Go 或源码安装](docs/install.md)

## 使用

```sh
$ cd myproject
$ treehouse get -b my-task # 进入新分支上的工作树
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # 运行任意智能体，修改代码并推送分支

$ exit                         # 归还工作树
🌳 Worktree returned to pool.
```

也可以把下面的指令交给你已经在用的智能体：

```text
从 https://github.com/kunchenguid/treehouse 安装 Treehouse。然后，为你在此仓库中启动的每个智能体使用 `treehouse get --lease` 分配独立的工作树，并在该智能体完成工作后归还它。
```

如果脚本只需要路径，不需要打开子 shell：

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## 你能获得什么

- **即取即用**：上次安装的依赖和构建缓存仍然保留。
- **互不冲突**：正在使用的工作树不会分给其他人。
- **带上本地文件**：提交 [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files)，在其中列出要复制到工作树的、被 Git 忽略的文件，例如 `.env`。
- **没有后台进程**：不需要守护进程，只需运行命令。默认使用 Git，实验性支持 Jujutsu。

## Treehouse 不会做的事

- 分配还有未提交或未合并工作的工作树，或分配属于另一个克隆的工作树。
- 未经确认就丢弃已跟踪文件中未提交的更改，或未跟踪且未被忽略的文件。执行 `exit` 前请先提交并推送，因为归还时工作树会被重置。对初始复制文件的修改请另存到其他位置；Treehouse 会直接删除这些副本，不会询问。
- 在你添加 `--yes` 之前，`treehouse prune` 不会删除任何内容。

## 文档

- [参考手册](docs/reference.md)：所有命令、选项和设置
- [恢复丢失的工作树池状态](docs/reference.md#recovering-missing-pool-state)
- [APFS 写时复制共享](docs/reference.md#apfs-copy-on-write-sharing)
- [配置文件](treehouse.toml.example)
- [工作原理与设计原因](docs/design.md)

## 参与贡献

[CONTRIBUTING.md](CONTRIBUTING.md)

## Star 历史

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="Star 历史趋势图" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
