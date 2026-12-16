<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">Worktrees verwalten, ohne sich um ihre Verwaltung zu kümmern.</h3>

<p align="center"><a href="README.md">English</a> · <a href="README.ar.md">العربية</a> · <strong>Deutsch</strong> · <a href="README.es.md">Español</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.ru.md">Русский</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="Treehouse-Demo" width="800" />
</p>

Gib jedem deiner Agenten eine eigene Kopie des Repositorys, die sofort bereitsteht.

Ein neuer Worktree für jede Agentensitzung startet ohne installierte Abhängigkeiten und ohne gefüllten Build-Cache.
Treehouse hält einen Pool von Worktrees vor und vergibt sie erneut. So können deine Agenten mit einer vorbereiteten Umgebung loslegen, ohne sich in die Quere zu kommen.

## Installation

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows: `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [Nix, Go und Quellcode](docs/install.md)

## Verwendung

```sh
$ cd myproject
$ treehouse get -b my-task # einen Worktree auf einem neuen Branch betreten
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # einen beliebigen Agenten starten, Änderungen vornehmen, den Branch pushen

$ exit                         # Worktree zurückgeben
🌳 Worktree returned to pool.
```

Oder gib dem Agenten, den du bereits nutzt, diese Anweisung:

```text
Installiere Treehouse von https://github.com/kunchenguid/treehouse. Gib dann jedem Agenten, den du in diesem Repository startest, mit `treehouse get --lease` einen eigenen Worktree und gib ihn zurück, wenn der Agent fertig ist.
```

Für ein Skript, das nur einen Pfad und keine Subshell braucht:

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## Das bekommst du

- **Sofort einsatzbereit** – Abhängigkeiten und Build-Cache sind vom letzten Mal noch da.
- **Keine Kollisionen** – Ein belegter Worktree wird niemand anderem zugeteilt.
- **Deine lokalen Dateien kommen mit** - Committe [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files), um von Git ignorierte Dateien wie `.env` aufzulisten, die in den Worktree kopiert werden sollen.
- **Nichts läuft im Hintergrund** – Kein Daemon, nur ein Befehl. Standardmäßig Git, experimentell Jujutsu.

## Was Treehouse nicht tut

- Einen Worktree vergeben, der noch nicht committete oder nicht gemergte Änderungen enthält oder zu einem anderen Klon gehört.
- Nicht committete Änderungen an versionierten Dateien oder unversionierte, nicht ignorierte Dateien ohne Nachfrage verwerfen. Committe und pushe vor `exit`: Bei der Rückgabe wird der Worktree zurückgesetzt. Sichere Änderungen an den hineinkopierten Dateien an anderer Stelle; Treehouse entfernt diese Kopien ohne Nachfrage.
- Mit `treehouse prune` etwas löschen, solange du nicht `--yes` hinzufügst.

## Dokumentation

- [Referenz](docs/reference.md) – alle Befehle, Optionen und Einstellungen
- [Fehlenden Poolzustand wiederherstellen](docs/reference.md#recovering-missing-pool-state)
- [Copy-on-Write-Freigabe unter APFS](docs/reference.md#apfs-copy-on-write-sharing)
- [Konfigurationsdatei](treehouse.toml.example)
- [Wie und warum es so funktioniert](docs/design.md)

## Mitwirken

[CONTRIBUTING.md](CONTRIBUTING.md)

## Entwicklung der Sterne

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="Diagramm zur Entwicklung der Sterne" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
