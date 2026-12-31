#!/bin/bash
set -euo pipefail

usage="usage: build-app.sh <output-directory> [universal|arm64|amd64]"
output=${1:?$usage}
architecture=${2:-universal}
version=${OPENDESK_VERSION:-0.1.0}
release=${OPENDESK_RELEASE:-${OPENDESK_VERSION:-}}
identity=${OPENDESK_SIGNING_IDENTITY:--}
minimum_macos=13.0

case $architecture in
  universal) architectures=(arm64 amd64) ;;
  arm64 | amd64) architectures=("$architecture") ;;
  *)
    echo "$usage" >&2
    exit 2
    ;;
esac

if [[ ! $version =~ ^[0-9]+(\.[0-9]+){0,2}$ ]]; then
  echo "OPENDESK_VERSION must be numbers separated by dots, got '$version'" >&2
  exit 2
fi

packaging=$(cd "$(dirname "$0")" && pwd)
host=$(cd "$packaging/../.." && pwd)
brand=$host/../brand
server_flag=$(bash "$packaging/../default-server.sh")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

binaries=()
for arch in "${architectures[@]}"; do
  clang_arch=$arch
  if [[ $arch == amd64 ]]; then
    clang_arch=x86_64
  fi
  flags="-O2 -arch $clang_arch -mmacosx-version-min=$minimum_macos"
  (
    cd "$host"
    CGO_ENABLED=1 GOOS=darwin GOARCH=$arch CC=clang CGO_CFLAGS="$flags" CGO_LDFLAGS="$flags" \
      go build -trimpath -ldflags "-s -w -X main.release=$release $server_flag" -o "$work/opendesk-host-$arch" ./cmd/opendesk-host
  )
  binaries+=("$work/opendesk-host-$arch")
done

mkdir -p "$output"
app=$(cd "$output" && pwd)/OpenDesk.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create "${binaries[@]}" -output "$app/Contents/MacOS/opendesk-host"
cp "$brand/OpenDesk.icns" "$brand"/tray{,Connected}Template{,@2x}.png "$brand"/desk{,Asleep}.png \
  "$app/Contents/Resources/"
sed "s/@VERSION@/$version/g" "$packaging/Info.plist" >"$app/Contents/Info.plist"
plutil -lint -s "$app/Contents/Info.plist"

signing=(--force --options runtime --sign "$identity")
if [[ $identity != - ]]; then
  signing+=(--timestamp)
fi
codesign "${signing[@]}" "$app"
codesign --verify --strict "$app"

echo "$app"
