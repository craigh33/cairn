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

Keep your coding agents’ memories and skills in one local library. Pick up a Claude Code project in Codex with the decisions you made and the skills you use.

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

Press **Space** to change the detected providers and **Enter** to start. You can leave them all unchecked. Cairn refreshes portable notes and selected Claude Code memories on every launch.

- **/** searches private memories. To keep one across machines, press **s** and review a copy in **.cairn**.
- **w** in a Git repository opens [Switch agent](docs/usage.md#switch-from-claude-code-to-codex). Choose Codex, Claude Code or [Antigravity](docs/usage.md#use-antigravity). Press **m** to include the optional project memory skill, **Enter** to preview and **y** to approve.
- **c** in Switch agent lets Cairn suggest [project preferences](docs/usage.md#project-preferences) from prompts. Press **v** on Overview to choose which agents receive them.
- **a** reviews individual skills and rules. **m** on Overview opens [Managed files](docs/usage.md#update-providers-from-cairn).

To [pick up tomorrow](docs/usage.md#wrap-up-and-resume), use `/cairn wrap-up` in Claude Code and `$cairn resume` in Codex after enabling the skill in both. Press **s** in Switch agent to opt into startup refresh.

With the memory skill enabled, try `$cairn What did we decide about migrations?` in a fresh Codex session or `/cairn` in Claude Code. The skill searches Cairn locally. A hosted agent may receive the results.

Optional [Obsidian notes](docs/providers/obsidian.md) are available from **Settings → o**.

[Install and upgrade](docs/releases/README.md) · [User guide](docs/usage.md) · [Provider support](docs/providers/README.md) · [Contributing](CONTRIBUTING.md) · [Apache 2.0](LICENSE)
