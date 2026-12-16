# Alternate installation methods

For the macOS, Linux, and Windows installers, see [Install](../README.md#install).

**Nix**

```sh
nix run github:kunchenguid/treehouse
# or pin a specific release tag:
nix run github:kunchenguid/treehouse/v3.1.2
```

Install into your Nix profile:

```sh
nix profile add github:kunchenguid/treehouse
```

Or add to your flake inputs:

```nix
treehouse = {
  url = "github:kunchenguid/treehouse";
  inputs.nixpkgs.follows = "nixpkgs";
};
```

The flake exposes `#default` and `#treehouse` package outputs, plus `apps` for `nix run`.

A Nix install upgrades through Nix: `treehouse update` refuses to run from the Nix store and the update notice stays silent there.

**Go**

```sh
go install github.com/kunchenguid/treehouse/v3@latest
```

**From source**

```sh
git clone https://github.com/kunchenguid/treehouse.git
cd treehouse
make install
```
