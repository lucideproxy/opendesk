#!/bin/bash
set -euo pipefail

output=${1:?usage: build-installer.sh <output-directory>}
version=${OPENDESK_VERSION:-0.1.0}
release=${OPENDESK_RELEASE:-${OPENDESK_VERSION:-}}
module=github.com/lucideproxy/opendesk/host
resource_tool=github.com/tc-hib/go-winres@v0.3.3

if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "OPENDESK_VERSION must look like 1.2.3, got '$version'" >&2
  exit 2
fi
if ! command -v makensis >/dev/null; then
  echo "install NSIS first: brew install makensis, or apt-get install nsis" >&2
  exit 1
fi

packaging=$(cd "$(dirname "$0")" && pwd)
host=$(cd "$packaging/../.." && pwd)
server_flag=$(bash "$packaging/../default-server.sh")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for arch in amd64 arm64; do
  program=$work/$arch/OpenDesk.exe
  (
    cd "$host"
    CGO_ENABLED=0 GOOS=windows GOARCH=$arch go build -trimpath \
      -ldflags "-s -w -H windowsgui -X $module/internal/app/bundle.packaged=yes -X main.release=$release $server_flag" \
      -o "$program" ./cmd/opendesk-host
    go run "$resource_tool" patch --no-backup --in "$packaging/resources.json" \
      --product-version "$version.0" --file-version "$version.0" "$program"
  )
done

mkdir -p "$output"
installer=$(cd "$output" && pwd)/OpenDesk-$version-setup.exe
LC_ALL=C.UTF-8 makensis -V2 -WX "-DVERSION=$version" "-DBUILD=$work" "-DOUTPUT=$installer" \
  "-DICON=$host/../brand/OpenDesk.ico" "$packaging/installer.nsi"

echo "$installer"
