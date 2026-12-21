# Install Cairn with Homebrew

Cairn ships binaries for macOS and Linux on arm64 and amd64. This repository also hosts the tap. The explicit URL tells Homebrew where to find it.

## Install

Choose one channel. Both provide the `cairn` command. Skip `cairn install`, which is only for manual downloads.

Before upgrading, [back up the full database](../architecture/storage.md#upgrades-and-concurrent-edits). On a new machine, [restore your trusted library](../usage.md#restore-on-another-machine) before running `cairn`.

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

[Back up the full database](../architecture/storage.md#upgrades-and-concurrent-edits) first. Both channels use the same data. The next launch can upgrade the database. Version 0.1.0 rejects newer schemas.

### From a release candidate to stable

The tap can lag GitHub releases. Check the stable version first.

```sh
brew update
brew info craigh33/cairn/cairn
```

**Only continue if Homebrew reports stable 0.2.0 or later.** If it still offers 0.1.0, keep `cairn-rc` installed. Version 0.1.0 cannot open the upgraded database.

```sh
brew uninstall craigh33/cairn/cairn-rc
brew install craigh33/cairn/cairn
cairn --version
```

### From stable to a release candidate

```sh
brew update
brew uninstall craigh33/cairn/cairn
brew install craigh33/cairn/cairn-rc
cairn --version
```

## Roll back or remove

Before launching an older version, [verify a restored copy of your data](../architecture/storage.md#rolling-back). For a specific earlier version, [download and verify its archive](README.md#choose-a-download).

To remove the candidate and tap, run the following commands. Your library and settings stay in your account. For stable, replace the package name with `craigh33/cairn/cairn`.

```sh
brew uninstall craigh33/cairn/cairn-rc
brew untap craigh33/cairn
```

See [Homebrew release reviews](../../CONTRIBUTING.md#homebrew-release-reviews) for publishing and retries.
