<p align="center">
  <img
    src="docs/images/readme-header.jpg"
    alt="Cairn — a stack of stones overlooking a Scottish loch at sunset"
    width="100%"
  />
</p>

# Cairn

Keep memories, instructions and skills for your coding agents in one local library. Preview what will change before sharing a skill or moving project guidance between Claude Code and Codex.

## Get started

On macOS or Linux, [install the release candidate with Homebrew](docs/releases/homebrew.md). While the repository is private, sign in with GitHub CLI and ensure Git has access.

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn-rc
```

[Download Cairn](https://github.com/craigh33/cairn/releases) for macOS, Linux or Windows. Extract the archive and open a terminal in that folder. SQLite is built in.

| Platform | Run now | Install for your user |
| --- | --- | --- |
| macOS or Linux | `./cairn` | `./cairn install` |
| Windows PowerShell | `.\cairn.exe` | `.\cairn.exe install` |

Press **Enter** on first launch. Open **Memories**, press **a** to write a note, then **Ctrl+S** and **y** to save it. Notes stay private until you choose to export them.

Press **i** to find existing agent context. Choose a provider, then press **m** for Claude project memories, **f** for reviewed Markdown or **Enter** to scan instructions, rules and skills.

## Why Cairn?

> … shared<br>
> with those who went before<br>
> and shall come after.

— Gael Turnbull, [*A Cairn*](https://www.scottishpoetrylibrary.org.uk/poem/cairn/), from *There Are Words* (Shearsman, 2006)

On a Scottish hill, a cairn helps the next walker find their way. A note about why you chose a particular design can do the same for the next person to open your project. Sometimes that’s you, six months later, using a different tool.

[Install and upgrade](docs/releases/README.md) · [User guide](docs/usage.md) · [Provider support](docs/providers/README.md) · [Contributing](CONTRIBUTING.md) · [Apache 2.0](LICENSE)
