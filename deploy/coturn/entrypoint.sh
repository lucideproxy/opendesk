#!/bin/sh
set -eu

: "${TURN_DOMAIN:?set TURN_DOMAIN in .env}"
: "${COTURN_SECRET:?set COTURN_SECRET in .env}"
: "${TURN_EXTERNAL_IP:?set TURN_EXTERNAL_IP to the public IP address of the TURN server}"

TURN_DOMAIN=$(echo "$TURN_DOMAIN" | tr '[:upper:]' '[:lower:]')

certificates=/caddy-data/caddy/certificates
runtime=/run/coturn
certificate_check_seconds=3600
turnserver_group=$(id -g nobody)
configuration=$runtime/turnserver.conf

newest_certificate() {
  find "$certificates" -name "$TURN_DOMAIN.crt" -exec ls -t {} + 2>/dev/null | head -n 1
}

publish_to_turnserver() {
  cp "$1" "$2.next"
  chgrp "$turnserver_group" "$2.next"
  chmod 640 "$2.next"
  mv "$2.next" "$2"
}

install_certificate() {
  publish_to_turnserver "${1%.crt}.key" "$runtime/turn.key"
  publish_to_turnserver "$1" "$runtime/turn.crt"
}

own_addresses() {
  ip -o addr show | awk '{ split($4, parts, "/"); print parts[1] }'
}

deny_own_addresses() {
  for address in $(own_addresses) "$TURN_EXTERNAL_IP"; do
    if [ "${TURN_ALLOW_SELF_RELAY:-false}" = true ]; then
      case "$address" in
        "$TURN_EXTERNAL_IP" | "${TURN_LISTEN_IP:-}") continue ;;
      esac
    fi
    echo "denied-peer-ip=$address"
  done
}

write_configuration() {
  cat /etc/dididesk/turnserver.conf
  echo "realm=$TURN_DOMAIN"
  echo "static-auth-secret=$COTURN_SECRET"
  echo "listening-port=${TURN_PORT:-3478}"
  echo "tls-listening-port=${TURN_TLS_PORT:-5349}"
  echo "min-port=${TURN_MIN_PORT:-49160}"
  echo "max-port=${TURN_MAX_PORT:-49400}"
  echo "external-ip=$TURN_EXTERNAL_IP"
  echo "cert=$runtime/turn.crt"
  echo "pkey=$runtime/turn.key"
  if [ -n "${TURN_LISTEN_IP:-}" ]; then
    echo "listening-ip=$TURN_LISTEN_IP"
    echo "relay-ip=$TURN_LISTEN_IP"
  fi
  deny_own_addresses
}

reload_renewed_certificate() {
  while sleep "$certificate_check_seconds"; do
    latest=$(newest_certificate)
    if [ -n "$latest" ] && ! cmp -s "$latest" "$runtime/turn.crt"; then
      install_certificate "$latest"
      kill -USR2 "$1"
    fi
  done
}

trap 'exit 0' TERM INT

until certificate=$(newest_certificate) && [ -f "${certificate%.crt}.key" ]; do
  echo "waiting for a certificate for $TURN_DOMAIN from Caddy"
  sleep 5
done
install_certificate "$certificate"
write_configuration >"$configuration"
chgrp "$turnserver_group" "$configuration"
chmod 640 "$configuration"

su -s /bin/sh nobody -c "test -r $configuration && exec turnserver -c $configuration" &
turnserver_pid=$!
reload_renewed_certificate "$turnserver_pid" &

trap 'kill -TERM "$turnserver_pid"' TERM INT
status=0
wait "$turnserver_pid" || status=$?
if kill -0 "$turnserver_pid" 2>/dev/null; then
  status=0
  wait "$turnserver_pid" || status=$?
fi
exit "$status"
