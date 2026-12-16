<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">Пользуйтесь рабочими деревьями, не тратя время на управление ими.</h3>

<p align="center"><a href="README.md">English</a> · <a href="README.ar.md">العربية</a> · <a href="README.de.md">Deutsch</a> · <a href="README.es.md">Español</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <strong>Русский</strong> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="Демонстрация Treehouse" width="800" />
</p>

Выдайте каждому агенту отдельную копию репозитория, сразу готовую к работе.

Если для каждого сеанса агента создавать рабочее дерево заново, в нём не будет установленных зависимостей, а кеш сборки будет пуст.
Treehouse хранит пул рабочих деревьев и выдаёт их повторно. Агенты начинают работу в подготовленной среде и не мешают друг другу.

## Установка

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows: `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [Установка через Nix, Go или из исходников](docs/install.md)

## Использование

```sh
$ cd myproject
$ treehouse get -b my-task # перейти в рабочее дерево на новой ветке
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # запустить любого агента, внести изменения и отправить ветку

$ exit                         # вернуть рабочее дерево
🌳 Worktree returned to pool.
```

Или передайте инструкцию агенту, которым уже пользуетесь:

```text
Установи Treehouse с https://github.com/kunchenguid/treehouse. Затем выдавай каждому агенту, которого запускаешь в этом репозитории, отдельное рабочее дерево командой `treehouse get --lease` и возвращай его, когда агент закончит работу.
```

Для скрипта, которому нужен только путь, без запуска вложенной оболочки:

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## Что вы получаете

- **Готовность к работе** — зависимости и кеш сборки сохраняются с предыдущего сеанса.
- **Без конфликтов** — занятое рабочее дерево не выдаётся никому другому.
- **Локальные файлы под рукой** - закоммитьте [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files), указав в нём игнорируемые Git файлы, например `.env`, которые нужно копировать в рабочее дерево.
- **Ничего не работает в фоне** — никакого демона, только команда. Git по умолчанию, Jujutsu в экспериментальном режиме.

## Чего Treehouse не делает

- Не выдаёт рабочее дерево, если в нём есть незакоммиченная или неслитая работа либо если оно принадлежит другому клону.
- Не удаляет без подтверждения незакоммиченные изменения в отслеживаемых файлах или неотслеживаемые файлы, не игнорируемые Git. Сделайте коммит и отправьте ветку перед `exit`: при возврате рабочее дерево сбрасывается. Сохраните правки в скопированных при подготовке файлах в другом месте; Treehouse удаляет эти копии без подтверждения.
- Ничего не удаляет через `treehouse prune`, пока вы не добавите `--yes`.

## Документация

- [Справочник](docs/reference.md) — все команды, флаги и настройки
- [Восстановление утраченного состояния пула](docs/reference.md#recovering-missing-pool-state)
- [Совместное использование файлов с копированием при записи на APFS](docs/reference.md#apfs-copy-on-write-sharing)
- [Файл настроек](treehouse.toml.example)
- [Как это работает и почему](docs/design.md)

## Как внести вклад

[CONTRIBUTING.md](CONTRIBUTING.md)

## История звёзд

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="График истории звёзд" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
