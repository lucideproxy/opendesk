#!/bin/bash
set -euo pipefail

server=${OPENDESK_DEFAULT_SERVER:-}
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
