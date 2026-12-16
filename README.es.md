<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">Gestiona worktrees sin tener que administrarlos.</h3>

<p align="center"><a href="README.md">English</a> · <a href="README.ar.md">العربية</a> · <a href="README.de.md">Deutsch</a> · <strong>Español</strong> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.ru.md">Русский</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="Demostración de Treehouse" width="800" />
</p>

Dale a cada uno de tus agentes su propia copia del repositorio, lista al instante.

Un worktree nuevo para cada sesión de un agente arranca sin dependencias instaladas y con la caché de compilación vacía.
Treehouse mantiene un grupo de worktrees y los vuelve a asignar. Así tus agentes empiezan con el entorno preparado y nunca interfieren entre sí.

## Instalación

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows: `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [Nix, Go y código fuente](docs/install.md)

## Uso

```sh
$ cd myproject
$ treehouse get -b my-task # entra en un worktree en una rama nueva
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # ejecuta cualquier agente, haz cambios y sube tu rama

$ exit                         # devuelve el worktree
🌳 Worktree returned to pool.
```

O dale esta instrucción al agente que ya usas:

```text
Instala Treehouse desde https://github.com/kunchenguid/treehouse. Después, da a cada agente que inicies en este repositorio su propio worktree con `treehouse get --lease` y devuélvelo cuando ese agente termine.
```

Para un script que necesita una ruta sin abrir una subshell:

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## Qué obtienes

- **Listo al instante**: se conservan las dependencias y la caché de compilación de la última vez.
- **Sin colisiones**: un worktree en uso no se asigna a nadie más.
- **Tus archivos locales te acompañan**: incluye [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files) en un commit para listar los archivos ignorados por Git, como `.env`, que se copiarán al worktree.
- **Nada en segundo plano**: no hay demonio, solo un comando. Git de forma predeterminada, Jujutsu de forma experimental.

## Lo que no hará

- Asignar un worktree que todavía tenga cambios sin confirmar o sin fusionar, o que pertenezca a otro clon.
- Descartar cambios sin confirmar en archivos rastreados o archivos sin rastrear y no ignorados sin preguntarte. Confirma los cambios y sube tu rama antes de ejecutar `exit`: al devolver un worktree, se restablece. Guarda en otro lugar las modificaciones de los archivos copiados al worktree; Treehouse elimina esas copias sin preguntarte.
- Borrar nada con `treehouse prune` hasta que añadas `--yes`.

## Documentación

- [Referencia](docs/reference.md): todos los comandos, opciones y ajustes
- [Recuperar el estado perdido del grupo de worktrees](docs/reference.md#recovering-missing-pool-state)
- [Uso compartido con copia en escritura en APFS](docs/reference.md#apfs-copy-on-write-sharing)
- [Archivo de configuración](treehouse.toml.example)
- [Cómo funciona y por qué](docs/design.md)

## Cómo contribuir

[CONTRIBUTING.md](CONTRIBUTING.md)

## Historial de estrellas

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="Gráfico del historial de estrellas" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
