<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">使用工作樹，不用費心管理。</h3>

<p align="center"><a href="README.md">English</a> · <a href="README.ar.md">العربية</a> · <a href="README.de.md">Deutsch</a> · <a href="README.es.md">Español</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.ru.md">Русский</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh-CN.md">简体中文</a> · <strong>繁體中文</strong></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="Treehouse 示範" width="800" />
</p>

給每個代理程式一份獨立的儲存庫副本，立刻就能使用。

每次啟動代理程式工作階段都建立新的工作樹，意味著尚未安裝相依套件，建置快取也是空的。
Treehouse 維護一個工作樹集區，回收並重新分配工作樹。代理程式可以在已準備好的環境中開始工作，不會互相干擾。

## 安裝

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows： `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [透過 Nix、Go 或原始碼安裝](docs/install.md)

## 使用方式

```sh
$ cd myproject
$ treehouse get -b my-task # 進入新分支上的工作樹
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # 執行任何代理程式、修改並推送分支

$ exit                         # 歸還工作樹
🌳 Worktree returned to pool.
```

也可以把下面的指示交給你已經在用的代理程式：

```text
從 https://github.com/kunchenguid/treehouse 安裝 Treehouse。接著，使用 `treehouse get --lease` 為你在此儲存庫啟動的每個代理程式分配獨立的工作樹，並在該代理程式完成工作後歸還。
```

若指令碼只需要路徑，不需要開啟子殼層：

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## 你能獲得什麼

- **立即可用**：上次安裝的相依套件和建置快取依然保留。
- **互不衝突**：使用中的工作樹不會分配給其他人。
- **帶上你的本機檔案**：提交 [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files)，在其中列出要複製到工作樹、被 Git 忽略的檔案，例如 `.env`。
- **沒有背景程序**：沒有常駐服務，只有指令。預設使用 Git，實驗性支援 Jujutsu。

## Treehouse 不會做的事

- 分配還有未提交或未合併工作的工作樹，或分配屬於其他複製儲存庫的工作樹。
- 未經確認就捨棄已追蹤檔案中未提交的變更，或未追蹤且未被忽略的檔案。執行 `exit` 前，請先提交並推送，因為歸還工作樹時會將它重設。對初始複製檔案的修改請另存到其他位置；Treehouse 會直接刪除這些副本，不會詢問。
- 在你加上 `--yes` 前，`treehouse prune` 不會刪除任何內容。

## 文件

- [參考手冊](docs/reference.md)：所有指令、旗標和設定
- [復原遺失的工作樹集區狀態](docs/reference.md#recovering-missing-pool-state)
- [APFS 寫入時複製共用](docs/reference.md#apfs-copy-on-write-sharing)
- [設定檔](treehouse.toml.example)
- [運作方式與設計原因](docs/design.md)

## 參與貢獻

[CONTRIBUTING.md](CONTRIBUTING.md)

## Star 歷史

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="Star 歷史圖表" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
