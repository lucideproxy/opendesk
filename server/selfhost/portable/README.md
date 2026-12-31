# OpenDesk server preview

Extract the entire zip into a new private folder. Install Bun 1.4.4 and open a terminal in that folder. No package installation or build is needed.

```sh
bun configure.mjs
bun opendesk.mjs
```

Open http://127.0.0.1:8080 on the same computer and create the first account. Further registration closes automatically. The default settings use a local address and direct connections only. Stop the server with Ctrl+C. Run the second command to restart.

## Connect another device

Set `PUBLIC_ORIGIN` in `.env` to the external HTTPS origin. Put a reverse proxy with TLS and WebSocket support in front of the server. Use the same HTTPS origin in the host app.

If the proxy connects from `127.0.0.1`, keep the loopback binding and add `OPENDESK_TRUSTED_PROXIES=127.0.0.1` to `.env`. Configure the proxy to append the connecting client's IP address to `X-Forwarded-For`. Otherwise visitors share the proxy's sign-in limit. Trust only the actual proxy address and prevent direct access to the upstream port. Leave the trusted proxy setting unset for standalone local use.

See [the self-hosting guide](self-hosting.md) for proxy, TURN and account settings. Set up a relay for networks that block direct connections. The Docker commands apply to the full source checkout.

## Customize the dashboard

Edit `.env` and put your logo in `branding/`. Keep the quotes around the color so Bun reads the leading `#`.

```dotenv
SERVER_NAME="Acme Remote"
ACCENT_COLOR="#0a7d55"
```

Restart the server after making changes. Keep .env and data private and backed up. Never share the folder after configuring it. Keep the original zip for another installation.
