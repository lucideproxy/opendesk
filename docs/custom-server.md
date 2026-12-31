# Run OpenDesk in your Bun backend

Use `@opendesk/selfhost` to start the same Bun listener, SQLite database and signaling rooms as the [self-hosted server](self-hosting.md). You can replace the dashboard, add HTTP endpoints and deliver account mail independently. If you just have a static frontend, set `OPENDESK_DASHBOARD_DIR` to its build directory with an `index.html` and use the standard server.

## Try the example

From the repository root with Bun 1.4.4, run

```sh
bun install --frozen-lockfile
PUBLIC_ORIGIN=http://127.0.0.1:8080 AUTH_SECRET="$(openssl rand -hex 32)" \
  bun run --cwd examples/custom-server start
```

Open [the status page](http://127.0.0.1:8080). It reads the server name and routes from OpenDesk at `/api/config` and the startup time from the example at `/app/status`. Use **Check again** to repeat both requests. Press Ctrl+C to stop.

The [example](../examples/custom-server/src/server.ts) defaults to loopback, closed registration and a local database in `examples/custom-server/data`. It builds its own [browser script](../examples/custom-server/src/status.ts) on startup. The page only shows status. For pairing, sign-in and remote control, keep the standard dashboard or implement those flows in your frontend.

## Add your own endpoints

The package is a private Bun workspace in this checkout. Copy the example to another directory under `examples/`, change its package name and run `bun install` at the root. Keep `"@opendesk/selfhost": "workspace:*"` in its dependencies. Importing the package starts no listener and registers no signal handlers.

For example, build the standard dashboard with `bun run --filter @opendesk/dashboard build` and replace the example's server file with the following code to add just one route.

```ts
import { readSettings, type ServerOptions, startServer } from "@opendesk/selfhost";

const options: ServerOptions = {
  application(request) {
    const { pathname } = new URL(request.url);
    if (request.method === "GET" && pathname === "/app/notice") {
      return Response.json({ notice: "Maintenance on Saturday" });
    }
    return new Response(null, { status: 404 });
  },
};

const server = await startServer(readSettings(process.env), options);
console.log(`Listening on port ${server.port}`);
```

Set `HOST=127.0.0.1` for local use. The standard settings default to all interfaces and first-account registration. Use a persistent random `AUTH_SECRET` of at least 32 characters in production. Set `PUBLIC_ORIGIN` to the exact external HTTPS origin, pass through WebSocket upgrades and configure only your own trusted proxies. See [reverse proxy setup](self-hosting.md#behind-your-own-reverse-proxy).

### Request handling

Both handlers receive a standard `Request` with its full path and return a `Response` or a promise of one. Routing runs in this order.

1. OpenDesk owns `/api` and everything under it, including auth, signaling and unknown API paths.
2. With `application` set, it receives `/app` and `/app/*` for all methods. Return your own 404 for unmatched paths. For methods other than GET, HEAD and OPTIONS, the request's `Origin` must match `PUBLIC_ORIGIN`.
3. Reserve `/branding/*` for the built-in logo and favicon handler. It handles lookups such as `/branding/logo` and returns 404 for unknown asset names.
4. The dashboard receives remaining GET and HEAD requests. Pass a `dashboard` handler to skip loading files from disk, or omit it for the standard file server with its single-page fallback. Other requests get a 404.

Custom routes are public unless your code authenticates and authorizes them. The origin check alone grants no identity. Use your own access checks and rate limits, a separate cookie name for your sessions and `Cache-Control: no-store` for private data. Both handlers run on the same origin as OpenDesk and can receive session cookies. Only run trusted code there, and avoid forwarding headers or logging credentials. The listener caps request bodies at 1 MiB.

Both handlers keep the dashboard security headers. Serve scripts and styles as separate same-origin files. Use relative URLs for the API and keep secrets on the server. For a viewer inside a separate application, see [embedding](embedding.md).

### Account mail

Pass a `mailer` to enable email verification and password reset. This sets `email` to true in `/api/config` and requires verification even for existing accounts with unverified addresses. Test delivery before enabling the mailer. If sign-in returns `EMAIL_NOT_VERIFIED`, let the user request a message with `POST /api/auth/send-verification-email` and a JSON body containing `email`. Without it, the standard self-hosted behavior is unchanged.

```ts
import type { Mail, Mailer } from "@opendesk/selfhost";

function queuedMailer(enqueue: (message: Mail) => void): Mailer {
  return { send: enqueue };
}
```

The server calls `send` synchronously with `to`, `subject`, `text` and `html`. Enqueue the message before returning. Your application handles delivery, errors and retries. Keep message bodies out of logs because they contain single-use links. A replacement dashboard needs pages at `/verify-email` and `/reset-password` that read the token from the URL fragment and complete the corresponding auth flow.

### Shutdown and storage

Await `server.stop()` from your application's shutdown hook. It stops accepting new requests, closes signaling sockets, drains pending HTTP work and cleanup, and closes SQLite. Repeated calls share the same promise. Close any queues or other resources your handlers use after it resolves. The [example](../examples/custom-server/src/server.ts) handles SIGINT and SIGTERM.

Keep the SQLite file on persistent storage with `OPENDESK_DATABASE`. Run one process per database because signaling rooms and rate limits live in memory. If you bundle your backend, ship [the migrations](../server/core/drizzle) alongside it and point `OPENDESK_MIGRATIONS_DIR` at that directory. Back up before upgrading because startup applies migrations automatically.
