#!/bin/sh
# Builds plugin packages: dist/<id>-<version>-linux-<arch>.tar.gz, holding <id>/plugin.toml, the
# program it names (static, for Linux), optional locales and <id>/README.md. Unpacking one into the plugin
# directory installs or upgrades the plugin; its data/ directory is left as it is.
#
#   plugins/build.sh <id> [arch ...]      arch: amd64, arm64 (default: both)
set -eu
cd "$(dirname "$0")"
[ $# -ge 1 ] || { echo "usage: $0 <id> [amd64|arm64 ...]" >&2; exit 2; }
id=$1
shift
[ -f "$id/plugin.toml" ] || { echo "$id/plugin.toml not found" >&2; exit 2; }
value() { sed -n "s/^$1 *= *\"\(.*\)\"/\1/p" "$id/plugin.toml" | head -n 1; }
version=$(value version)
command=$(value command)
[ -n "$version" ] && [ -n "$command" ] || { echo "$id/plugin.toml needs version and command" >&2; exit 2; }
[ $# -gt 0 ] || set -- amd64 arm64
(cd "$id" && go vet ./... && go test ./...)
mkdir -p dist
for arch in "$@"; do
  stage=$(mktemp -d)
  mkdir "$stage/$id"
  (cd "$id" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags "-s -w" -o "$stage/$id/$command" .)
  cp "$id/plugin.toml" "$stage/$id/"
  for locale in "$id"/locales/*.toml; do
    [ -f "$locale" ] || continue
    mkdir -p "$stage/$id/locales"
    cp "$locale" "$stage/$id/locales/"
  done
  [ ! -f "$id/README.md" ] || cp "$id/README.md" "$stage/$id/"
  chmod 755 "$stage/$id/$command"
  out="dist/$id-$version-linux-$arch.tar.gz"
  # COPYFILE_DISABLE keeps macOS tar from adding ._ files.
  COPYFILE_DISABLE=1 tar -czf "$out" -C "$stage" "$id"
  rm -rf "$stage"
  echo "$out"
done
