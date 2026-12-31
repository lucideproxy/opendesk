#!/bin/bash
set -euo pipefail

server=${OPENDESK_DEFAULT_SERVER:-}
if [[ -n $server && ! $server =~ ^https://[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?(:[0-9]{1,5})?/?$ ]]; then
  echo "OPENDESK_DEFAULT_SERVER must be an HTTPS origin such as https://desk.example.com" >&2
  exit 2
fi
printf '%s' "-X github.com/lucideproxy/opendesk/host/internal/app.defaultServer=$server"
