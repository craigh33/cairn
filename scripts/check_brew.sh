#!/usr/bin/env bash
# Disposable Homebrew runners only. Optionally upgrade from a previous formula.
set -euo pipefail
formula=${1:?expected a formula path}
tag=${2:?expected the published tag}
previous=${3:-}
name=$(basename "$formula" .rb)
case "$name" in
  cairn) sibling=cairn-rc ;;
  cairn-rc) sibling=cairn ;;
  *) echo "Unexpected formula name" >&2; exit 1 ;;
esac
tap=craigh33/cairn-ci
package="$tap/$name"
export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_ANALYTICS=1
prefix=$(brew --prefix)
uname -sm
if brew tap | grep -Fxq "$tap" || [[ -e "$prefix/bin/cairn" || -L "$prefix/bin/cairn" ]]; then
  echo "Use a disposable runner without an existing test tap or Cairn installation" >&2
  exit 1
fi
if brew list --formula | grep -Eq '^cairn(-rc)?$'; then
  echo "Refusing to change an existing installation" >&2
  exit 1
fi
work=$(mktemp -d)
cleanup() {
  if [[ -d "$prefix/Cellar/$name" ]]; then
    brew uninstall "$package" || true
  fi
  if [[ -n "${tapped:-}" ]]; then
    brew untap "$tap" || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT

# A local tap lets brew run its normal install and checksum verification before merge.
mkdir -p "$work/tap/Formula" "$work/home"
git -C "$work/tap" init -q
cp "${previous:-$formula}" "$work/tap/Formula/$name.rb"
git -C "$work/tap" add Formula
git -C "$work/tap" -c user.name=CI -c user.email=ci@example.invalid commit -qm "test: verify formula"
brew tap "$tap" "file://$work/tap"
tapped=1
target="$(brew --repository "$tap")/Formula/$name.rb"
chmod a+r "$target"
# Trust only this regenerated, verified formula on the disposable runner.
export XDG_CONFIG_HOME="$work/config"
brew trust --formula "$package"

run_cairn() {
  env -i HOME="$work/home" "$prefix/bin/cairn" "$@"
}
if [[ -n "$previous" ]]; then
  brew install "$package"
  run_cairn init
  run_cairn memory add "Before upgrade"
  cp "$formula" "$target"
fi

brew style "$target"
brew audit --formula "$package"
# Reproduce the public tap layout without granting trust to the other channel.
cp "Formula/$sibling.rb" "${target%/*}/"
brew info "$package" | grep -F "stable ${tag#v} "
if [[ -n "$previous" ]]; then
  brew upgrade "$package"
  run_cairn memory search upgrade | grep -F 'Before upgrade'
else
  brew install "$package"
fi
test "$(run_cairn --version)" = "cairn $tag"
brew test "$package"
run_cairn init
run_cairn memory add "Check offline persistence"
run_cairn memory search persistence | grep -F 'Check offline persistence'
brew uninstall "$package"
test ! -e "$prefix/bin/cairn"
test -s "$work/home/.local/state/cairn/cairn.sqlite"
