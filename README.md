<p align="center">
  <img
    src="docs/images/readme-header.jpg"
    alt="Cairn — a stack of stones overlooking a Scottish loch at sunset"
    width="100%"
  />
</p>

<p align="center">
  <a href="https://github.com/craigh33/cairn/releases/latest"><img alt="Latest stable release" height="24" src="https://img.shields.io/github/v/release/craigh33/cairn?style=for-the-badge&amp;logo=github&amp;logoColor=white&amp;label=stable&amp;labelColor=10364a&amp;color=0e7774" /></a>
  <a href="https://github.com/craigh33/cairn/releases?q=rc"><img alt="Latest release candidate" height="24" src="https://img.shields.io/github/v/release/craigh33/cairn?include_prereleases&amp;filter=*-rc.*&amp;sort=semver&amp;style=for-the-badge&amp;logo=github&amp;logoColor=white&amp;label=RC&amp;labelColor=10364a&amp;color=b64e17" /></a>
  <a href="https://github.com/craigh33/cairn/actions/workflows/ci-release.yaml?query=branch%3Amain+event%3Apush"><img alt="CI Release workflow on pushes to main" height="24" src="https://img.shields.io/github/actions/workflow/status/craigh33/cairn/ci-release.yaml?branch=main&amp;event=push&amp;style=for-the-badge&amp;logo=githubactions&amp;logoColor=white&amp;label=CI%20Release&amp;labelColor=10364a" /></a>
  <a href="go.mod"><img alt="Minimum Go version" height="24" src="https://img.shields.io/github/go-mod/go-version/craigh33/cairn?style=for-the-badge&amp;logo=go&amp;logoColor=white&amp;label=go&amp;labelColor=10364a&amp;color=087c9b" /></a>
  <a href="LICENSE"><img alt="Apache 2.0 licence" height="24" src="https://img.shields.io/github/license/craigh33/cairn?style=for-the-badge&amp;logo=apache&amp;logoColor=white&amp;label=licence&amp;labelColor=10364a&amp;color=516472" /></a>
</p>

# Cairn

> … shared<br>with those who went before<br>and shall come after.

— Gael Turnbull, [*A Cairn*](https://www.scottishpoetrylibrary.org.uk/poem/cairn/), from *There Are Words* (Shearsman, 2006)

On a Scottish hill, a cairn helps the next walker find their way. A note about why you chose a particular design can do the same for the next person to open your project. Sometimes that’s you, six months later, using a different tool.

Cairn keeps coding decisions in a private database. Search your memories, share a project with another agent or take selected notes and skills with you in `.cairn`.

## Get started

Upgrading? [Back up the database](docs/architecture/storage.md#upgrades-and-concurrent-edits) first. Moving machines? [Restore your trusted `.cairn`](docs/usage.md#restore-on-another-machine) before launch.

### Stable release

On macOS or Linux, install with [Homebrew](docs/releases/homebrew.md).

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn
```

Check `cairn --version`. [Switch agent](docs/usage.md#switch-agents), [project handoffs](docs/usage.md#wrap-up-and-resume) and [project preferences](docs/usage.md#project-preferences) require stable 0.2.0 or later. If Homebrew still offers 0.1.0, keep your existing candidate or [try a release candidate](docs/usage.md#try-a-release-candidate). Check the tap version before [switching back to stable](docs/releases/homebrew.md#switch-channels).

### Manual download

On Windows or without Homebrew, [verify and run the binary](docs/releases/README.md#choose-a-download). Use `cairn install` only to copy a manual download to your user bin directory.

### First launch

Run `cairn` from any directory. Choose providers with **Space** and **Enter**, then review [automatic memory sync](docs/usage.md#sync-to-your-providers). On an existing installation, press **g** on Overview. With your approval, Cairn saves eligible memories in `.cairn` and sends personal and project notes to your chosen providers in every new session. Open **Memories** and press **/** to search, or press **i** on Overview to [import a memory](docs/usage.md#bring-in-existing-memories).

[User guide](docs/usage.md) · [Provider support](docs/providers/README.md) · [Architecture](docs/architecture/README.md) · [Contributing](CONTRIBUTING.md) · [Apache 2.0](LICENSE)
