#!/usr/bin/env bash
# Downloads the Linux build of a Runnel release, checks it against SHA256SUMS of the
# release and unpacks the binary to <dir>/runnel-<version>.
#   .github/scripts/get-runnel.sh v0.1.0-alpha.17 bin
set -euo pipefail

version="${1:?usage: get-runnel.sh <version> <dir>}"
dir="${2:?usage: get-runnel.sh <version> <dir>}"
if [[ ! "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "invalid version '$version'" >&2
  exit 2
fi
if [[ -x "$dir/runnel-$version" ]]; then
  exit 0
fi

base="https://github.com/runnelhq/runnel/releases/download/$version"
archive="runnel_${version#v}_linux_amd64.tar.gz"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

curl -fsSL --retry 3 -o "$tmp/SHA256SUMS" "$base/SHA256SUMS"
curl -fsSL --retry 3 -o "$tmp/$archive" "$base/$archive"
(cd "$tmp" && grep " $archive\$" SHA256SUMS | sha256sum -c --strict -)
tar -xzf "$tmp/$archive" -C "$tmp"
mkdir -p "$dir"
install -m 0755 "$tmp/runnel_${version#v}_linux_amd64/runnel" "$dir/runnel-$version"
"$dir/runnel-$version" version
