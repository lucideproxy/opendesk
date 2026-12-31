# Self-hosting OpenDesk

For public access, you can run one server with Docker Compose. It serves the dashboard, the API and signaling behind Caddy, which gets HTTPS certificates for you, and it can run coturn next to them as your own relay. Video and input never pass through the OpenDesk server itself, only through a relay if the route you pick uses one.

## Try a portable server with Bun

Download the [portable server ZIP](https://opendesk.rip/download#server) and extract it into a new private folder. You can also build it yourself. Run `bun install` and `bun scripts/build-selfhost.ts` from the repository root. The script prints a fresh folder in `build/` containing the server, dashboard, database migrations, setup utility and guides. You can copy that folder to another computer running Bun 1.4.4. It needs no workspace dependencies.

From that folder, run `bun configure.mjs` once to generate a private secret and local settings, then `bun opendesk.mjs`. Open [the local dashboard](http://127.0.0.1:8080) and create the first account. Running setup again leaves your existing settings intact. Keep `.env` and `data/` private and back them up. Only distribute a fresh build folder.

This starts on loopback with direct connections only. To connect other machines, use [a reverse proxy](#behind-your-own-reverse-proxy) and the external HTTPS origin. For a proxy connecting from `127.0.0.1`, set `OPENDESK_TRUSTED_PROXIES=127.0.0.1` in the portable server’s `.env` and have the proxy append the client address to `X-Forwarded-For`. Only trust the actual proxy. The [branding settings](#your-own-name-logo-and-links) also work in the portable folder. For custom routes or a different dashboard, see [the server API](custom-server.md).

## What you need for Docker Compose

- A Linux server with a public IP address, Docker and the Compose plugin. coturn uses host networking, so Docker Desktop isn't a supported place to run it.
- A domain name, such as `desk.example.com`.
- A second name, such as `turn.example.com`, if you run coturn. It has to differ from the first.

## Quick start

1. **Point DNS at the server.** Create an `A` record for each name. Skip `AAAA` records unless you've enabled IPv6 in Docker, because otherwise every IPv6 visitor looks like the same address to the rate limiter and they lock each other out.
2. **Open the ports** listed below.
3. **Get the code and create your settings.**

   ```sh
   git clone https://github.com/lucideproxy/opendesk
   cd opendesk/deploy
   ./setup.sh
   ```

   `setup.sh` writes `.env` with fresh secrets and never overwrites values you've already set. Edit `DOMAIN` and choose your routes.

4. **Start it.**

   ```sh
   docker compose up -d --build
   ```

5. **Create your account** at `https://desk.example.com` straight away. The first account is yours, and sign-up closes behind it.

## Accounts

`SIGNUP` in `.env` is `first`, `open` or `closed`. To add someone, set `SIGNUP=open`, run `docker compose up -d`, let them register, then set it back to `first` and run `docker compose up -d` again. While it's `open`, anyone who finds the server can register and use your relay.

If sign-up is already closed when you first visit, someone else registered before you. There's nothing of yours in the database yet, so delete it and start again:

```sh
docker compose down
docker volume rm opendesk_data
docker compose up -d
```

## Your own name, logo and links

The server reads its branding from `.env` and the `deploy/branding` folder when it starts, so the stock image works and there's nothing to fork or rebuild. All of it is optional.

| Setting                | What it changes                                                            | Example                               |
| ---------------------- | -------------------------------------------------------------------------- | ------------------------------------- |
| `SERVER_NAME`          | Name in the header, sign-in page and tab titles, up to 64 characters       | `Acme Remote`                         |
| `ACCENT_COLOR`         | Buttons, highlights and art, as `#` and six hex digits                     | `#0a7d55`                             |
| `HELP_URL`             | A Help link on the sign-in page and in the account menu                    | `mailto:it@example.com`               |
| `MAC_DOWNLOAD_URL`     | A Mac download button where people add a computer                          | `https://files.example.com/mac.zip`   |
| `WINDOWS_DOWNLOAD_URL` | The same for Windows                                                       | `https://files.example.com/setup.exe` |
| `branding/logo.*`      | The mark in the header and on the sign-in page: `.svg`, `.png`, `.webp`    | `branding/logo.svg`                   |
| `branding/favicon.*`   | The browser tab icon: `.svg`, `.png`, `.ico`. The logo if you leave it out | `branding/favicon.png`                |

For example, to run it as Acme Remote:

1. **Add the pictures.** From `deploy/`, copy them in and make sure the container's user can read them:

   ```sh
   cp ~/acme-mark.svg branding/logo.svg
   chmod 644 branding/logo.svg
   ```

2. **Edit `.env`.**

   ```sh
   SERVER_NAME=Acme Remote
   ACCENT_COLOR="#0a7d55"
   HELP_URL=https://help.example.com/remote
   WINDOWS_DOWNLOAD_URL=https://files.example.com/opendesk-setup.exe
   ```

3. **Apply it.** The server reads both only when it starts:

   ```sh
   docker compose up -d --force-recreate server
   ```

Use a roughly square logo that reads on a dark background, because it's shown small with the name beside it. A PNG favicon also becomes the icon on iPhone home screens. The dashboard lightens an accent that would be too dark to see, and picks black or white button text to match.

Links have to start with `https://` and can't contain a username or password. They can also be a path on your own domain, such as `/files/setup.exe`, if your proxy serves it, because the OpenDesk server doesn't host files for you. Everything here is visible to anyone who opens the sign-in page, so don't put private links or tokens in it.

Pictures can be up to 512 KB. They're served from your own domain, and the dashboard's content security policy stays as strict as before, so nothing is fetched from anyone else. An SVG with scripts, or one that loads something from outside the file, is refused. Convert text to paths, since a linked font won't load.

The host app keeps the OpenDesk name and icon, and so do the instructions that refer to them.

Without Compose, behind [your own HTTPS proxy](#behind-your-own-reverse-proxy), pass the same settings and mount the folder:

```sh
docker build -f deploy/Dockerfile -t opendesk:local .
docker run -d -p 127.0.0.1:8080:8080 -v opendesk_data:/data \
  -v "$PWD/branding:/app/branding:ro" --env-file opendesk.env \
  opendesk:local
```

There `opendesk.env` also needs `PUBLIC_ORIGIN=https://desk.example.com`, `AUTH_SECRET` and your proxy's address in `OPENDESK_TRUSTED_PROXIES`.

On Cloudflare the same settings are `vars` in `wrangler.jsonc`. The Worker has no folder to read, so it keeps the standard logo and favicon.

## Ports

| Port          | Protocol    | Used by | Needed for                                       |
| ------------- | ----------- | ------- | ------------------------------------------------ |
| 80            | TCP         | Caddy   | Certificates and the redirect to HTTPS           |
| 443           | TCP and UDP | Caddy   | Dashboard, API and signaling (UDP is HTTP/3)     |
| 3478          | TCP and UDP | coturn  | TURN and STUN                                    |
| 5349          | TCP         | coturn  | TURN over TLS                                    |
| 49160 - 49400 | UDP         | coturn  | Relayed media, set by `TURN_MIN_PORT` and `_MAX` |

Without coturn you only need 80 and 443.

## Choosing routes

`OPENDESK_ROUTES` is an ordered list of `cloudflare`, `coturn` and `direct`. The viewer tries them in that order, gives each one about four seconds (`ROUTE_TIMEOUT_MS`), and for the next ten minutes starts with whichever one worked. The server won't start if a route you list is missing its settings.

**`direct`** connects the two machines to each other. It costs you nothing and has the least delay, but it fails behind strict firewalls and some NATs, and each side learns the other's IP address. It finds public addresses through `stun:stun.cloudflare.com:3478`; with coturn running you can set `STUN_URLS=stun:turn.example.com:3478` to keep Cloudflare out of it. `STUN_URLS` takes at most eight comma-separated addresses, and so does `COTURN_URLS`, which Compose fills in for you.

**`cloudflare`** relays through Cloudflare's TURN service. There's nothing to run and no ports to open, but you need a Cloudflare account, relayed traffic is billed to it, and TURN over TLS is only offered on Cloudflare's own hostname, so a network that only lets your domain through won't reach it. Create a TURN key in the Cloudflare dashboard and set `TURN_KEY_ID` and `TURN_KEY_API_TOKEN`.

**`coturn`** relays through your own server, on your own domain, including over TLS. Relayed video uses your bandwidth both in and out, and you're the one keeping it patched and reachable.

Put `direct` first, with a relay after it for the networks that block it. That has the least delay and only uses the relay when it's needed. Putting a relay first keeps the viewer's IP address from the computer being controlled, at the price of some delay and relay traffic. It doesn't work the other way round: the computer still offers the viewer its own addresses.

## Relay budgets

Limits can reset every day or every month, always at midnight UTC. For a limited trial, these example settings reserve at most 30 minutes per account within a 300-minute shared daily allowance. Set real limits from your own budget.

```dotenv
RELAY_MINUTES_PER_DAY=30
RELAY_TOTAL_MINUTES_PER_DAY=300
RELAY_TTL_SECONDS=600
SECURITY_EVENTS=hashed
```

For a monthly allowance use `RELAY_MINUTES_PER_MONTH` and `RELAY_TOTAL_MINUTES_PER_MONTH` instead. The server won't start with both kinds set, so clear one before you switch. Switching needs no migration, but the new allowance doesn't count time already used under the old one. A blank setting is off.

A shared limit requires a smaller per-account limit. Projects charge their owner's allowance. Reservations count against the UTC day or month in which they were made, so a connection that runs past midnight uses what it already reserved before it draws on the new day, and unused time goes back to the day that paid for it. Direct connections still work after a relay limit is reached. Only enable [security events](security-events.md) after choosing who can see logs and how long to keep them. The sign-in page discloses logging. Raw IP addresses require `SECURITY_EVENTS=ip`.

For public access, enable both limits. A per-account limit alone reserves Cloudflare time minute by minute, so an unsuccessful credential revocation can leave uncounted time until expiry.

With both limits on, Cloudflare credentials reserve their full lifetime up front, up to ten minutes or the account limit, whichever is smaller. A successful early revocation returns unused time. A failed revocation keeps the reservation. Coturn always reserves ten minutes because issued credentials cannot be recalled. A smaller remaining allowance cannot start a coturn session. Active connections that outlast the initial reservation need additional minutes. If a renewal runs late, elapsed time in the current day or month still counts. The panel can show more than the configured limit after an interruption.

**Settings → Relay usage** shows used and reserved time for the account, and with a daily limit the UTC day and when it resets. **Stats** in the viewer shows the bytes this browser counted in the current session, including direct traffic and reconnects. For provider traffic use [Cloudflare TURN analytics](https://developers.cloudflare.com/realtime/turn/analytics/) grouped by `keyId` and `customIdentifier` with `ingressBytes` and `egressBytes`. Keep analytics credentials on the operator side. For your own relays, measure transfer at each relay and apply [coturn capacity and allocation limits](https://github.com/coturn/coturn/blob/master/examples/etc/turnserver.conf). Time limits cannot guarantee a byte limit or a maximum invoice.

### Limiting repeat signups and relay use on a public Worker

With a relay budget set, `RELAY_ABUSE_PROTECTION=on` also checks the same allowance against a first-party browser cookie and the viewer’s public IPv4 address or IPv6 /64. People sharing a public address can share a limit. These are extra checks on the same reservation, so the shared total counts the time once. The cookie lasts 24 hours and is independent of the account session. The server stores keyed hashes for the checks. Direct connections do not reserve time.

The protected dashboard loads FingerprintJS locally when submitting a signup. It sends an origin- and day-specific digest to throttle repeat attempts. The fingerprint is optional and never authorizes a connection. Clearing cookies and changing networks can defeat device matching. Keep the server-wide allowance as a backstop.

### Cloudflare relay traffic

On a Worker with Cloudflare TURN, set `TURN_ANALYTICS_ACCOUNT_ID` and add a separate `TURN_ANALYTICS_TOKEN` secret with **Account Analytics Read** for that account. The signed-in user's Settings page then shows incoming and outgoing bytes for the previous 24 complete hours, refreshed at most once every five minutes per active Worker instance. Direct traffic, project grants and other users are excluded. If the provider is unavailable the dashboard shows that instead of a zero.

[Cloudflare can sample these totals](https://developers.cloudflare.com/realtime/turn/replacing-existing/#how-to-bill-end-users-for-their-turn-usage). The provider measures relay traffic, while the streaming panel measures traffic observed by the browser. Use the provider's billing records to reconcile charges.

## Running coturn

Set these in `.env`, then run `docker compose up -d`:

```sh
OPENDESK_ROUTES=direct,coturn
COMPOSE_PROFILES=coturn
TURN_DOMAIN=turn.example.com
TURN_EXTERNAL_IP=203.0.113.20
```

`TURN_EXTERNAL_IP` is the public address of the TURN server. coturn waits for Caddy to obtain the certificate for `TURN_DOMAIN`, and picks up renewals within an hour.

coturn refuses to relay to private, loopback and link-local ranges, and to the server's own addresses, so nobody with an account can use it to reach your internal network. If machines on the server's network have public IPv6 addresses, also set `TURN_LISTEN_IP` to the server's IPv4 address, which turns off IPv6 relaying. The one case this gets in the way of is a **controlled computer on a network that blocks outgoing UDP**: both ends then have to meet on the relay, which means coturn relaying to itself. Set `TURN_ALLOW_SELF_RELAY=true` for that, knowing it also lets signed-in users send UDP to services listening on the TURN server's public address.

The same refusal applies to a **server you host at home**. Computers on that network share the server's public address, so to coturn they are the server. `TURN_ALLOW_SELF_RELAY=true` lifts the refusal, but your router also has to loop traffic for its public address back inside, which not every router does, so keep `direct` in `OPENDESK_ROUTES`.

To stop running coturn, empty `COMPOSE_PROFILES`, take `coturn` out of `OPENDESK_ROUTES`, empty `TURN_DOMAIN`, and remove the container, which Compose otherwise leaves running even through `docker compose down`:

```sh
docker compose --profile coturn rm --stop --force coturn
docker compose up -d
```

If you already run coturn elsewhere with `use-auth-secret`, set `TURN_DOMAIN`, `TURN_PORT`, `TURN_TLS_PORT` and `COTURN_SECRET` to match it and leave `COMPOSE_PROFILES` empty. Caddy will log that it can't get a certificate for that name, which you can ignore.

### TURN on port 443

Some networks only allow port 443, and Caddy already has it. Only one of them can own that port on a given address, so you have two choices.

- **Keep 5349** (the default). It needs nothing extra and gets through most networks, but not the ones that allow 443 alone.
- **Use a second public IP.** Point `DOMAIN` at the first and `TURN_DOMAIN` at the second, then set:

  ```sh
  CADDY_HTTPS_IP=203.0.113.10
  TURN_LISTEN_IP=203.0.113.20
  TURN_EXTERNAL_IP=203.0.113.20
  TURN_TLS_PORT=443
  ```

  On clouds that NAT public addresses, `CADDY_HTTPS_IP` and `TURN_LISTEN_IP` are the private addresses behind your two public ones, and `TURN_EXTERNAL_IP` stays public. Port 80 must still reach Caddy on both.

## Behind your own reverse proxy

If something else already owns ports 80 and 443, leave Caddy out. Run `docker compose down` if the stack is up, add this to `.env`, then run `docker compose up -d --build`:

```sh
COMPOSE_FILE=compose.yml:compose.proxy.yml
```

The server now listens on `127.0.0.1:8080`, or the port in `OPENDESK_PORT`. Your proxy has to serve HTTPS for `DOMAIN`, pass WebSocket upgrades through and append the client's address to `X-Forwarded-For`. The server believes that header only from the Docker network's gateway, which is where a proxy on the same machine appears to come from. If your proxy is itself a container, connect it to the `opendesk_web` network, point it at `server:8080` and set `OPENDESK_TRUSTED_PROXIES` to its address there. coturn takes its certificate from Caddy, so it can't run in this setup: use `cloudflare`, `direct` or a coturn you run separately.

## Upgrades

Back up first, because the server migrates its database when it starts and there's no downgrade.

```sh
git pull
docker compose pull caddy coturn
docker compose up -d --build --force-recreate
```

`--force-recreate` matters: without it Compose keeps a container whose `Caddyfile` or coturn files changed, along with the old settings. Use it after editing those files yourself, too. Once releases are published you can skip the local build and run the released image with `docker compose pull && docker compose up -d --force-recreate`.

## Lost password

Run this on the server, and open the link it prints within 30 minutes to choose a new one:

```sh
docker compose exec server opendesk reset-password
```

With several accounts, add the email of the one to reset. The new password signs that account out everywhere, which also ends any running sessions. Its computers stay paired, so signing in again is all it takes to connect.

## Backups

The database is in the `opendesk_data` volume and the secrets are in `.env`, and you need both. The first contains password hashes, so these commands make files only you can read, which Git ignores. Copy them off the server, along with `branding/` if you use it.

```sh
docker compose stop server
(umask 077 && docker compose run --rm -T --no-deps --entrypoint tar server czf - -C /data . >opendesk-data.tar.gz)
cp -p .env opendesk-env.backup
docker compose start server
```

To restore, on this server or a new one, put both files in `deploy/` and run:

```sh
cp -p opendesk-env.backup .env
docker compose build server
docker compose stop server
docker compose run --rm -T --no-deps --entrypoint sh server -c \
  'cd /data && old=replaced-$(date +%s) && mkdir $old && find . -maxdepth 1 -name "opendesk.sqlite*" -exec mv {} $old \; && tar xzf -' <opendesk-data.tar.gz
docker compose up -d
```

Whatever database was there before stays in a `replaced-` folder inside the volume until you delete it. On a new server, also point DNS at it and update any IP addresses in `.env`.

## Troubleshooting

**The server keeps restarting.** `docker compose logs server` ends with a line starting `opendesk:` that names the setting. `DOMAIN` is a bare name such as `desk.example.com`, without `https://` or a path. `coturn, but COTURN_URLS ... is not set` means `TURN_DOMAIN` is empty.

**`cannot use branding file` or `cannot read the branding folder`.** The rest of the line has the reason. `permission denied` means the container's user can't read it: run `chmod 755 branding && chmod 644 branding/logo.*`.

**Startup fails because networks overlap.** Another Docker network already uses `172.30.57.0/24`. Set `OPENDESK_NETWORK_PREFIX` in `.env` to the first three numbers of a free private range, such as `10.213.7`.

**coturn says it's waiting for a certificate.** `TURN_DOMAIN` doesn't resolve to this server, or port 80 is closed. `docker compose logs caddy` has the reason.

**The relay route never connects.** Check that 3478, the TLS port and the whole relay range are open in both the host firewall and your provider's, and that `TURN_EXTERNAL_IP` is the public address.

**Sign-in says the request came from another origin.** The address in the browser has to be exactly `https://DOMAIN`.

**A computer or an embedded site is refused although its settings are right.** Tokens live for minutes, so check that the clocks on the server and the other machine are synchronized.

**"Too many requests" for everyone at once.** The server sees one address for all visitors. That happens with IPv6 as described in the quick start, with another proxy or CDN in front of Caddy, which this setup doesn't expect, or with your own proxy at an address that `OPENDESK_TRUSTED_PROXIES` doesn't cover.
