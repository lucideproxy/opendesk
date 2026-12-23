# Dididesk

Open-source remote desktop that runs in the browser. Control your own computers through Cloudflare Workers or your own server, or embed the viewer in your product.

Video and input go over WebRTC, through a relay or straight between the two machines, and never through the Dididesk server. The computer being controlled decides who gets in, so the server that introduces the two can't let anyone in by itself. Whoever serves the web page is a different matter, [because they can change its code](docs/architecture.md#known-limits).

## Status

Dididesk is under active development and isn't ready for real use yet.

- The host app is for macOS. Windows and Linux hosts are planned.
- It hasn't had an independent security audit.
- There are no releases and nothing is published to npm, so you build from source.

## Quick start

All three uses need the repository, [Bun](https://bun.sh) 1.4.4, and a computer running the host app.

```sh
git clone https://github.com/lucideproxy/opendesk dididesk
cd dididesk
bun install
```

### The host app

Building it needs macOS 13 or later, the Go version in [`host/go.mod`](host/go.mod) and the Xcode command line tools.

```sh
bash host/packaging/macos/build-app.sh build
```

That writes `build/Dididesk.app`. Open it, and it asks for the address of your server, which is one of the two below. It then shows a pairing code to type into the server's dashboard, or into your own app if you embed Dididesk.

Closing its window leaves it running in the menu bar. macOS asks you to allow Screen Recording and Accessibility before it can show the screen or take input.

Turn on **Virtual monitor** in its settings to share a separate screen that fits the device you connect from. It relies on an undocumented part of macOS, so an update could break it, and the app then shares your main screen instead.

The app is unsigned, so macOS treats every new build as a different app. After an update you pair the Mac again and click **Turn On…** for both permissions again. To avoid that on a Mac you build for yourself, sign with your own certificate by setting `DIDIDESK_SIGNING_IDENTITY` to its SHA-1 from `security find-identity -v -p codesigning`.

### Hosted on Cloudflare

The Worker serves the dashboard, the API and signaling, with D1 for storage and a Durable Object for each computer. You need a Cloudflare account and a TURN key from its dashboard.

```sh
cd server/worker
bun run wrangler login
bun run wrangler d1 create dididesk
```

In [`wrangler.jsonc`](server/worker/wrangler.jsonc), add the printed `database_id` to the D1 binding and set `PUBLIC_ORIGIN` to the address the Worker will have. Then build the dashboard, set the secrets and deploy:

```sh
bun run --filter @dididesk/dashboard build
bun run wrangler secret put AUTH_SECRET
bun run wrangler secret put TURN_KEY_ID
bun run wrangler secret put TURN_KEY_API_TOKEN
bun run deploy
```

`AUTH_SECRET` is any random string of 32 characters or more.

Create your account as soon as the deploy finishes. The first account is yours and sign-up closes behind it. If it's already closed on your first visit, someone got there before you, so clear the accounts and register straight away:

```sh
bun run wrangler d1 execute dididesk --remote --command "DELETE FROM user"
```

If you lose your password, `bun run reset-password` prints a link where you choose a new one.

To have people confirm their address and reset their own password, turn on [Email Sending](https://developers.cloudflare.com/email-service/) for a domain in your account and set `EMAIL_FROM` to an address on it, such as `desk@example.com`. Sending to anyone but yourself needs the Workers Paid plan. Accounts made before that confirm their address the next time they sign in.

The landing page in [`client/site`](client/site) can share the domain. Deploy it as its own Worker and add it to the dashboard's `wrangler.jsonc` as a service binding named `SITE`. It then answers at `/`, and the dashboard stays at `/machines`.

To let more people in later, set `SIGNUP` in `wrangler.jsonc` to `open` and deploy again. It takes `first`, which is the default, `open` or `closed`.

### Self-hosted

One Docker Compose file runs the server behind Caddy, with coturn as an optional relay of your own. You need a Linux server and a domain.

```sh
cd deploy
./setup.sh
```

Set `DOMAIN` in the new `.env`, then start it:

```sh
docker compose up -d --build
```

Create your account straight away, because the first account is yours and sign-up closes behind it. [The self-hosting guide](docs/self-hosting.md) covers ports, routes, coturn, adding people and what to do if sign-up is already closed.

### Embedded in your app

Your app keeps its own login and subscription check. Your backend pairs computers with a project key and signs a short-lived grant for each session, and the page renders `<RemoteDesktop>` from `@dididesk/react`. It needs one of the two servers above.

```sh
cd examples/embed
cp .env.example .env
```

Set `DIDIDESK_URL` in `.env` to your server's address and run `bun run key`. Add the key it prints to `.env`, register the proof it prints in your server's dashboard within five minutes, then start the example with `bun run start`. [The embedding guide](docs/embedding.md) walks through it, including the single endpoint to add to an existing backend.

## Repository layout

| Folder                                 | Contents                                               |
| -------------------------------------- | ------------------------------------------------------ |
| [`host/`](host)                        | The Go app on the computer being controlled            |
| [`client/sdk`](client/sdk)             | `@dididesk/client`, the viewer in plain TypeScript     |
| [`client/react`](client/react)         | `@dididesk/react`                                      |
| [`client/dashboard`](client/dashboard) | The web app for accounts, pairing and viewing          |
| [`client/site`](client/site)           | The project's website                                  |
| [`client/ui`](client/ui)               | Components and styles the dashboard and website share  |
| [`server/core`](server/core)           | API, accounts and signaling, shared by both servers    |
| [`server/worker`](server/worker)       | The Cloudflare Worker                                  |
| [`server/selfhost`](server/selfhost)   | The Bun server                                         |
| [`shared/`](shared)                    | Protocol schemas, signing code and cross-language data |
| [`deploy/`](deploy)                    | Docker Compose, Caddy and coturn                       |
| [`examples/embed`](examples/embed)     | A small site with its own login that embeds Dididesk   |
| [`tests/e2e`](tests/e2e)               | Tests that stream from a host to a real browser        |
| [`brand/`](brand)                      | Logo and icons                                         |

## Checks

```sh
bun run check
```

This runs formatting, lint, the no-comments rule, type checks, TypeScript and Go tests, and the dashboard build. The browser tests are separate and need Google Chrome:

```sh
bun run --filter @dididesk/client test:browser
bun run e2e
```

[CONTRIBUTING.md](CONTRIBUTING.md) has the setup details.

## Documentation

- [Architecture](docs/architecture.md): how the pieces fit, the trust model and its limits
- [Protocol](docs/protocol.md)
- [Embedding](docs/embedding.md)
- [Self-hosting](docs/self-hosting.md)
- [Security policy](SECURITY.md)

## License

[Apache-2.0](LICENSE). The bundled Geist fonts are under the [SIL Open Font License](client/ui/src/fonts/LICENSE.txt).
