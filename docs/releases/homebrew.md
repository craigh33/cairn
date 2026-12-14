# Install Cairn with Homebrew

Cairn ships binaries for macOS and Linux on arm64 and amd64. This repository also hosts the tap. The explicit URL tells Homebrew where to find it.

## Install

Choose one channel. Both provide the `cairn` command. Run `cairn` to open the app. Skip `cairn install`, which is only for manual downloads.

### Stable release

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn
cairn --version
```

For subsequent releases, run `brew upgrade craigh33/cairn/cairn`.

### Pre-release

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn-rc
cairn --version
```

For subsequent release candidates, run `brew upgrade craigh33/cairn/cairn-rc`.

## Verify the installation

If Homebrew asks for trust, review the [formula](../../Formula) and run `brew trust --formula` with your chosen package name before retrying. Homebrew checks the archive’s SHA-256 before installing.

## Restore with a Brewfile

For a stable installation, add these lines to your Brewfile. To follow pre-releases, change the formula name to `craigh33/cairn/cairn-rc`.

```ruby
tap "craigh33/cairn", "https://github.com/craigh33/cairn.git"
brew "craigh33/cairn/cairn"
```

## Switch channels

[Back up your library](../architecture/storage.md#transfer-and-recovery) before switching. Each channel follows its latest reviewed formula, so a new GitHub release may appear before the tap updates.

To switch from a pre-release to stable, run the following commands. Reverse the package names to switch back.

```sh
brew update
brew uninstall craigh33/cairn/cairn-rc
brew install craigh33/cairn/cairn
cairn --version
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
