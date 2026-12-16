<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">Gerencie worktrees sem ter de administrá-las.</h3>

<p align="center"><a href="README.md">English</a> · <a href="README.ar.md">العربية</a> · <a href="README.de.md">Deutsch</a> · <a href="README.es.md">Español</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <strong>Português (Brasil)</strong> · <a href="README.ru.md">Русский</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="Demonstração do Treehouse" width="800" />
</p>

Dê a cada agente sua própria cópia do repositório, pronta para uso imediato.

Uma nova worktree para cada sessão de um agente começa sem dependências instaladas e com o cache de compilação vazio.
O Treehouse mantém um conjunto de worktrees e as redistribui, para que seus agentes comecem com o ambiente pronto e não interfiram uns nos outros.

## Instalação

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows: `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [Nix, Go e código-fonte](docs/install.md)

## Uso

```sh
$ cd myproject
$ treehouse get -b my-task # entre em uma worktree em uma nova branch
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # execute qualquer agente, faça alterações e envie sua branch

$ exit                         # devolva a worktree
🌳 Worktree returned to pool.
```

Ou passe esta instrução ao agente que você já usa:

```text
Instale o Treehouse de https://github.com/kunchenguid/treehouse. Depois, use `treehouse get --lease` para dar a cada agente que você iniciar neste repositório sua própria worktree e devolva-a quando o agente terminar.
```

Para um script que precisa de um caminho sem abrir um subshell:

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## O que você ganha

- **Pronto para uso imediato**: as dependências e o cache de compilação da última sessão continuam lá.
- **Sem colisões**: uma worktree em uso não é atribuída a mais ninguém.
- **Seus arquivos locais vão junto**: faça commit de [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files) para listar os arquivos ignorados pelo Git, como `.env`, que serão copiados para a worktree.
- **Nada rodando em segundo plano**: não há daemon, só um comando. Git por padrão, Jujutsu em fase experimental.

## O que o Treehouse não faz

- Entregar uma worktree que ainda tenha alterações sem commit ou sem merge, ou que pertença a outro clone.
- Descartar alterações sem commit em arquivos rastreados ou arquivos não rastreados e não ignorados sem perguntar. Faça commit e envie sua branch antes de usar `exit`: uma worktree devolvida é redefinida. Salve em outro lugar as edições nos arquivos copiados para a worktree; o Treehouse remove essas cópias sem perguntar.
- Excluir qualquer coisa com `treehouse prune` até você adicionar `--yes`.

## Documentação

- [Referência](docs/reference.md): todos os comandos, opções e configurações
- [Recuperar o estado ausente do conjunto de worktrees](docs/reference.md#recovering-missing-pool-state)
- [Compartilhamento com cópia na escrita no APFS](docs/reference.md#apfs-copy-on-write-sharing)
- [Arquivo de configuração](treehouse.toml.example)
- [Como funciona e por quê](docs/design.md)

## Como contribuir

[CONTRIBUTING.md](CONTRIBUTING.md)

## Histórico de estrelas

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="Gráfico do histórico de estrelas" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
