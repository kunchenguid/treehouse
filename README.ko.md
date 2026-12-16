<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">관리 부담 없이 워크트리를 관리하세요.</h3>

<p align="center"><a href="README.md">English</a> · <a href="README.ar.md">العربية</a> · <a href="README.de.md">Deutsch</a> · <a href="README.es.md">Español</a> · <a href="README.fr.md">Français</a> · <a href="README.ja.md">日本語</a> · <strong>한국어</strong> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.ru.md">Русский</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="Treehouse 데모" width="800" />
</p>

각 에이전트에게 바로 쓸 수 있는 전용 저장소 사본을 제공하세요.

에이전트 세션마다 새 워크트리를 만들면 설치된 의존성이 없고 빌드 캐시도 비어 있습니다.
Treehouse는 워크트리를 풀에 보관했다가 다시 할당합니다. 에이전트는 준비된 환경에서 시작하고 서로의 작업에 영향을 주지 않습니다.

## 설치

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows: `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [Nix, Go 및 소스에서 설치](docs/install.md)

## 사용법

```sh
$ cd myproject
$ treehouse get -b my-task # 새 브랜치의 워크트리로 이동
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # 원하는 에이전트를 실행하고, 변경한 뒤 브랜치를 푸시

$ exit                         # 워크트리 반환
🌳 Worktree returned to pool.
```

또는 이미 사용하는 에이전트에게 다음과 같이 지시하세요.

```text
https://github.com/kunchenguid/treehouse 에서 Treehouse를 설치하세요. 그런 다음 이 저장소에서 시작하는 에이전트마다 `treehouse get --lease`로 전용 워크트리를 할당하고, 해당 에이전트의 작업이 끝나면 반환하세요.
```

서브셸 없이 경로만 필요한 스크립트라면 다음과 같이 사용합니다.

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## 제공하는 기능

- **즉시 사용 가능**: 지난번에 설치한 의존성과 빌드 캐시가 남아 있습니다.
- **충돌 방지**: 사용 중인 워크트리는 다른 사람에게 할당하지 않습니다.
- **로컬 파일도 함께 사용**: `.env`처럼 Git이 무시하는 파일 중 워크트리에 복사할 파일을 [`.worktreeinclude`](docs/reference.md#seeding-gitignored-files)에 나열하고 커밋하세요.
- **백그라운드 실행 없음**: 데몬 없이 명령만 실행합니다. 기본값은 Git이며 Jujutsu는 실험적으로 지원합니다.

## 하지 않는 일

- 커밋하지 않았거나 병합하지 않은 작업이 남은 워크트리, 또는 다른 클론에 속한 워크트리는 할당하지 않습니다.
- 추적 중인 파일의 커밋하지 않은 변경 사항이나 추적되지 않으며 무시 대상도 아닌 파일을 확인 없이 버리지 않습니다. 반환한 워크트리는 초기화되므로 `exit` 전에 커밋하고 푸시하세요. 초기 복사된 파일의 수정 내용은 다른 곳에 저장하세요. Treehouse는 확인 없이 해당 복사본을 삭제합니다.
- `--yes`를 추가하기 전에는 `treehouse prune`으로 아무것도 삭제하지 않습니다.

## 문서

- [레퍼런스](docs/reference.md): 모든 명령, 플래그, 설정
- [누락된 풀 상태 복구](docs/reference.md#recovering-missing-pool-state)
- [APFS의 쓰기 시 복사 공유](docs/reference.md#apfs-copy-on-write-sharing)
- [설정 파일](treehouse.toml.example)
- [동작 방식과 설계 이유](docs/design.md)

## 기여하기

[CONTRIBUTING.md](CONTRIBUTING.md)

## 스타 추이

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="스타 추이 차트" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
