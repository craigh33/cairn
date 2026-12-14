# Install Cairn with Homebrew

Cairn ships binaries for macOS and Linux on arm64 and amd64. This repository also hosts the tap. The explicit URL tells Homebrew where to find it.

## Install the release candidate

While the repository is private, install [GitHub CLI](https://cli.github.com/) and sign in with an account that can read Cairn. If Git already has HTTPS access, you can skip `gh auth setup-git`.

```sh
gh auth login --hostname github.com
gh auth setup-git --hostname github.com
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn-rc
cairn --version
```

Run `cairn` to open the app. Skip `cairn install`, which is only for manual downloads.

If Homebrew asks for trust, review [the formula](../../Formula/cairn-rc.rb) and run `brew trust --formula craigh33/cairn/cairn-rc` before retrying. Homebrew checks the archive’s SHA-256 before installing. For access errors, run `gh release list --repo craigh33/cairn` to check release access separately from Git access. Keep credentials out of the tap URL and your dotfiles.

To restore the same package with `brew bundle`, add these lines to your Brewfile after setting up GitHub access.

```ruby
tap "craigh33/cairn", "https://github.com/craigh33/cairn.git"
brew "craigh33/cairn/cairn-rc"
```

## Update or switch channels

[Back up your library](../architecture/storage.md#transfer-and-recovery) before upgrading. Each channel follows its latest reviewed formula, so a new GitHub release may appear before the tap updates.

```sh
brew update
brew upgrade craigh33/cairn/cairn-rc
cairn --version
```

The stable package becomes available with the first stable formula. Candidates only update `cairn-rc`. Both install the same `cairn` command, so remove the current package before switching. For example, once stable is available, switch with these commands. Reverse the names to opt back into candidates.

```sh
brew uninstall craigh33/cairn/cairn-rc
brew install craigh33/cairn/cairn
```

## Roll back or remove

To try an earlier release, [download and verify its archive](README.md#choose-a-download). From the extracted folder, run the older binary directly. Check compatibility with an isolated copy of your data before opening your main library. An older binary may reject a newer schema.

```sh
./cairn --version
env -i HOME="$(mktemp -d)" TERM="$TERM" ./cairn
```

To remove the candidate and tap, run the following commands. Your library and settings stay in your account. For stable, replace the package name with `craigh33/cairn/cairn`.

```sh
brew uninstall craigh33/cairn/cairn-rc
brew untap craigh33/cairn
```

See [Homebrew release reviews](../../CONTRIBUTING.md#homebrew-release-reviews) for publishing and retries.
