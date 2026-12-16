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

Cairn keeps your coding agents’ memories and skills in a local library. Pick up a Claude Code project in Codex with the decisions you made and the skills you use.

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

To try the latest candidate, use the [pre-release instructions](docs/usage.md#try-a-release-candidate).

### Manual download

On Windows or without Homebrew, [download and run the binary](docs/releases/README.md#choose-a-download). Use `cairn install` only if you want to copy a manual download to your user bin directory.

### First launch

Choose providers with **Space** and press **Enter**. Cairn refreshes portable notes and supported Claude Code memories. Press **/** to find a decision or **w** to [switch agents](docs/usage.md#switch-from-claude-code-to-codex).

[User guide](docs/usage.md) · [Provider support](docs/providers/README.md) · [Contributing](CONTRIBUTING.md) · [Apache 2.0](LICENSE)
