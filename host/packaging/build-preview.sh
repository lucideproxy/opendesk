#!/bin/bash
set -euo pipefail
usage="usage: build-preview.sh 1.2.3 NEW_FOLDER PRIVATE_KEY_FILE"
version=${1:?$usage}
destination=${2:?$usage}
key=${3:?$usage}
if [[ ! $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ || ! -f $key ]]; then
  echo "$usage" >&2
  exit 2
fi

umask 077
packaging=$(cd "$(dirname "$0")" && pwd)
key=$(cd "$(dirname "$key")" && pwd)/$(basename "$key")
mkdir -p "$(dirname "$destination")"
mkdir "$destination"
destination=$(cd "$destination" && pwd)
work=$(mktemp -d)
umask 022
trap 'rm -rf "$work"' EXIT
export OPENDESK_VERSION="$version" OPENDESK_RELEASE="$version"
export OPENDESK_DEFAULT_SERVER=https://opendesk.rip
export OPENDESK_SIGNING_IDENTITY=-
unset OPENDESK_NOTARY_KEY
OPENDESK_UPDATE_PUBLIC_KEY=$(cat "$packaging/update-key.pub")
export OPENDESK_UPDATE_PUBLIC_KEY
cd "$packaging/.."

for arch in arm64 amd64; do
  app="$work/$arch/OpenDesk.app"
  bash packaging/macos/build-app.sh "$work/$arch" "$arch"
  bash packaging/macos/make-dmg.sh "$app" "$destination/OpenDesk-$version-$arch-unsigned.dmg"
  zip="$destination/OpenDesk-$version-$arch.zip"
  ditto -c -k --norsrc --keepParent "$app" "$zip"
  ditto -x -k "$zip" "$work/test-$arch"
  codesign --verify --strict --deep "$work/test-$arch/OpenDesk.app"
done
bash packaging/windows/build-installer.sh "$work"
mv "$work/OpenDesk-$version-setup.exe" "$destination/OpenDesk-$version-windows-setup.exe"
bash packaging/linux/build-archive.sh "$destination"

server=$(cd .. && bun scripts/build-selfhost.ts | tail -1)
test -f "$server/opendesk.mjs" && test -f "$server/configure.mjs" || exit 1
if [[ -e "$server/.env" || -e "$server/data" ]]; then
  echo "Expected a fresh server build" >&2
  exit 1
fi
ditto -c -k --norsrc "$server" "$destination/opendesk-server-$version.zip"

public=$(go run ./cmd/opendesk-release sign -key "$key" -version "$version" -dir "$destination")
if [[ $public != "$OPENDESK_UPDATE_PUBLIC_KEY" ]]; then
  echo "Wrong key for this release. Do not publish these files." >&2
  exit 1
fi
go run ./cmd/opendesk-release verify -public packaging/update-key.pub -dir "$destination"
cd "$destination"
shasum -a 256 -- ./* > SHA256SUMS
shasum -a 256 -c SHA256SUMS
