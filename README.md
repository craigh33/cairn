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

Keep memories, instructions and skills for your coding agents in one local library. Preview what will change before sharing a skill or moving project guidance between Claude Code and Codex.

## Get started

On macOS or Linux, choose one [Homebrew](docs/releases/homebrew.md) channel. Homebrew manages upgrades. Skip `cairn install`.

### Stable release

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn
cairn
```

### Pre-release

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn-rc
cairn
```

### Manual download

[Download a release](https://github.com/craigh33/cairn/releases), [verify the archive](docs/releases/README.md#choose-a-download) and extract it. Run Cairn directly from that folder. Only use `install` if you want a separate copy in your user bin directory.

| Platform | Run directly | Optional manual install |
| --- | --- | --- |
| macOS or Linux | `./cairn` | `./cairn install` |
| Windows PowerShell | `.\cairn.exe` | `.\cairn.exe install` |

### First launch

Choose which providers to sync. Cairn preselects detected tools. Press **Space** to toggle and **Enter** to save in `~/.cairn/settings.toml`. Cairn refreshes portable notes and, if selected, Claude Code memory topics on each launch.

Review existing instructions, rules and skills together or press **Esc** to skip. Resume with **a** on Overview. Use **m** to [review updates to agent files](docs/usage.md#update-providers-from-cairn).

Open **Memories** to search with **/**, add a private note with **a** or [share a copy](docs/usage.md#share-a-memory) with **s**.

[Install and upgrade](docs/releases/README.md) · [User guide](docs/usage.md) · [Provider support](docs/providers/README.md) · [Contributing](CONTRIBUTING.md) · [Apache 2.0](LICENSE)
