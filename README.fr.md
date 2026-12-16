<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">Des worktrees sans avoir à les gérer.</h3>

<p align="center"><a href="README.md">English</a> · <a href="README.ar.md">العربية</a> · <a href="README.de.md">Deutsch</a> · <a href="README.es.md">Español</a> · <strong>Français</strong> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.ru.md">Русский</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="Démonstration de Treehouse" width="800" />
</p>

Donnez à chacun de vos agents sa propre copie du dépôt, prête à l’emploi.

Un nouveau worktree pour chaque session d’agent démarre sans dépendances installées et avec un cache de compilation vide.
Treehouse conserve une réserve de worktrees et les réattribue. Vos agents démarrent dans un environnement déjà préparé, sans se gêner.

## Installation

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows : `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [Nix, Go et code source](docs/install.md)

## Utilisation

```sh
$ cd myproject
$ treehouse get -b my-task # entrer dans un worktree sur une nouvelle branche
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # lancer l’agent de votre choix, apporter des modifications et pousser votre branche

$ exit                         # rendre le worktree
🌳 Worktree returned to pool.
```

Ou donnez cette consigne à l’agent que vous utilisez déjà :

```text
Installe Treehouse depuis https://github.com/kunchenguid/treehouse. Donne ensuite à chaque agent que tu lances dans ce dépôt son propre worktree avec `treehouse get --lease`, puis rends-le quand l’agent a terminé.
```

Pour un script qui a besoin d’un chemin sans ouvrir de sous-shell :

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## Ce que vous y gagnez

- **Prêt à l’emploi** : les dépendances et le cache de compilation de la dernière session sont toujours là.
- **Pas de collisions** : un worktree en cours d’utilisation n’est attribué à personne d’autre.
- **Vos fichiers locaux vous suivent** : commitez [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files) pour y lister les fichiers ignorés par Git, comme `.env`, à copier dans le worktree.
- **Rien en arrière-plan** : pas de démon, juste une commande. Git par défaut, Jujutsu à titre expérimental.

## Ce que Treehouse ne fera pas

- Attribuer un worktree qui contient encore des modifications non commitées ou non fusionnées, ou qui appartient à un autre clone.
- Supprimer sans vous demander des modifications non commitées de fichiers suivis ou des fichiers non suivis et non ignorés. Commitez vos modifications et poussez votre branche avant `exit` : un worktree rendu est réinitialisé. Enregistrez ailleurs les modifications apportées aux fichiers copiés dans le worktree ; Treehouse supprime ces copies sans vous demander.
- Supprimer quoi que ce soit avec `treehouse prune` tant que vous n’ajoutez pas `--yes`.

## Documentation

- [Référence](docs/reference.md) : toutes les commandes, options et tous les réglages
- [Récupérer l’état manquant de la réserve de worktrees](docs/reference.md#recovering-missing-pool-state)
- [Partage par copie sur écriture avec APFS](docs/reference.md#apfs-copy-on-write-sharing)
- [Fichier de configuration](treehouse.toml.example)
- [Comment cela fonctionne et pourquoi](docs/design.md)

## Contribuer

[CONTRIBUTING.md](CONTRIBUTING.md)

## Historique des étoiles

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="Graphique de l’historique des étoiles" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
