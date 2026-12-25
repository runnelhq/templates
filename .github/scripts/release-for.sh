#!/usr/bin/env bash
# Prints the release of Runnel to check templates of a minVersion with: the release
# itself, or, while it is not out yet, its newest release candidate (v1.1.0 → v1.1.0-rc.2),
# which counts as the release (only fixes follow it). Needs gh with GH_TOKEN.
#   .github/scripts/release-for.sh v1.1.0
set -euo pipefail

version="${1:?usage: release-for.sh <version>}"
if [[ ! "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "invalid version '$version'" >&2
  exit 2
fi

tags="$(gh api 'repos/runnelhq/runnel/releases?per_page=100' --jq '.[] | select(.draft | not) | .tag_name')"
if grep -qxF "$version" <<<"$tags"; then
  echo "$version"
  exit 0
fi
rc="$(grep -E "^${version//./\\.}-rc\.[0-9]+\$" <<<"$tags" | sort -V | tail -n 1 || true)"
if [[ -z "$rc" ]]; then
  echo "no release and no release candidate of Runnel $version" >&2
  exit 1
fi
echo "$rc"
