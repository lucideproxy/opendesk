#!/bin/bash
set -euo pipefail

server=${OPENDESK_DEFAULT_SERVER:-https://opendesk.rip}
if [[ -n $server && ! $server =~ ^https://[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?(:[0-9]{1,5})?/?$ ]]; then
  echo "OPENDESK_DEFAULT_SERVER must be an HTTPS origin such as https://desk.example.com" >&2
  exit 2
fi
if [[ $server =~ :([0-9]+)/?$ ]]; then
  port=$((10#${BASH_REMATCH[1]}))
  if (( port < 1 || port > 65535 )); then
    echo "OPENDESK_DEFAULT_SERVER must use a port from 1 to 65535" >&2
    exit 2
  fi
fi
printf '%s' "-X github.com/lucideproxy/opendesk/host/internal/app.defaultServer=$server"
key=${OPENDESK_UPDATE_PUBLIC_KEY:-}
if [[ -n $key ]]; then
  if [[ ! $key =~ ^[A-Za-z0-9+/]{43}=$ ]]; then
    echo "OPENDESK_UPDATE_PUBLIC_KEY must be a base64 Ed25519 public key" >&2
    exit 2
  fi
  printf ' %s' "-X github.com/lucideproxy/opendesk/host/internal/updates.publicKey=$key"
fi
