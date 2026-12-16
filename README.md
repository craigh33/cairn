<p align="center">
  <img
    src="docs/images/readme-header.jpg"
    alt="Cairn — a stack of stones overlooking a Scottish loch at sunset"
    width="100%"
  />
</p>

# Cairn

> … shared<br>with those who went before<br>and shall come after.

— Gael Turnbull, [*A Cairn*](https://www.scottishpoetrylibrary.org.uk/poem/cairn/), from *There Are Words* (Shearsman, 2006)

On a Scottish hill, a cairn helps the next walker find their way. A note about why you chose a particular design can do the same for the next person to open your project. Sometimes that’s you, six months later, using a different tool.

Cairn keeps your coding agents’ memories and skills in one local library. Find a past decision, then choose what to share when you switch tools.

[![Latest stable release](https://img.shields.io/github/v/release/craigh33/cairn?label=stable&color=006b69)](https://github.com/craigh33/cairn/releases/latest)
[![Build status on main](https://img.shields.io/github/actions/workflow/status/craigh33/cairn/ci-release.yaml?branch=main&label=build)](https://github.com/craigh33/cairn/actions/workflows/ci-release.yaml?query=branch%3Amain)
[![Apache 2.0 licence](https://img.shields.io/github/license/craigh33/cairn?label=licence&color=006b69)](LICENSE)

## Get started

### Stable release

On macOS or Linux, install with [Homebrew](docs/releases/homebrew.md) and open Cairn in your project.

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn
cairn
```

### Pre-release

[Try a release candidate](docs/usage.md#try-a-release-candidate) for the latest features, including [Switch agent](docs/usage.md#switch-agents).

### Manual download

On Windows or without Homebrew, [download and run the binary](docs/releases/README.md#choose-a-download). Use `cairn install` only if you want to copy a manual download to your user bin directory.

### First launch

Choose providers with **Space** and save with **Enter**. Press **i** to [import a reviewed note](docs/usage.md#bring-in-existing-memories), then **/** on Overview to find it. Already have `.cairn`? [Restore your library](docs/usage.md#restore-on-another-machine).

[User guide](docs/usage.md) · [Provider support](docs/providers/README.md) · [Architecture](docs/architecture/README.md) · [Contributing](CONTRIBUTING.md) · [Apache 2.0](LICENSE)
