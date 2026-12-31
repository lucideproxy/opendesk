# OpenDesk server preview

Extract the entire zip into a new private folder. Install Bun 1.4.4 and open a terminal in that folder. No package installation or build is needed.

```sh
bun configure.mjs
bun opendesk.mjs
```

Open http://127.0.0.1:8080 on the same computer and create the first account. Further registration closes automatically. The default settings use a local address and direct connections only. Stop the server with Ctrl+C. Run the second command to restart.

For access from other devices, set PUBLIC_ORIGIN in .env to your external HTTPS origin and put a TLS reverse proxy with WebSocket support in front of the server. Keep the local binding when the proxy runs on the same computer. Set the host app to the same HTTPS origin. Set up a relay for networks that block direct connections. See self-hosting.md for proxy, TURN, account and branding settings. The Docker commands there apply to the full source checkout.

To customize this copy, edit SERVER_NAME and ACCENT_COLOR in .env and place a logo in branding. Restart the server after making changes. Keep .env and data private and backed up. Never share the folder after configuring it. Keep the original zip for another installation.
