#!/bin/bash
set -euo pipefail

output=${1:?usage: build-archive.sh <output-directory>}
release=${OPENDESK_RELEASE:-${OPENDESK_VERSION:-dev}}
if [[ ! $release =~ ^[[:alnum:]][[:alnum:].+-]*$ ]]; then
  echo "invalid release name" >&2
  exit 2
fi

host=$(cd "$(dirname "$0")/../.." && pwd)
server_flag=$(bash "$host/packaging/default-server.sh")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$output"
output=$(cd "$output" && pwd)
export COPYFILE_DISABLE=1

ownership=(--owner=0 --group=0 --numeric-owner)
if [[ $(tar --version) == *bsdtar* ]]; then
  ownership=(--uid 0 --gid 0 --uname root --gname root)
fi

for arch in amd64 arm64; do
  name=opendesk-host-$release-linux-$arch
  mkdir "$work/$name"
  (
    cd "$host"
    CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -mod=readonly -trimpath \
      -ldflags "-s -w -X main.release=$release $server_flag" -o "$work/$name/opendesk-host" ./cmd/opendesk-host
    cp ../LICENSE ../docs/linux.md "$work/$name/"
  )
  tar "${ownership[@]}" -czf "$output/$name.tar.gz" -C "$work" "$name"
  echo "$output/$name.tar.gz"
done
