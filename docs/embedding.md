# Embedding OpenDesk

Your app keeps its own accounts and its own idea of who has paid. OpenDesk only asks your backend for a short-lived signed grant each time a browser wants to see a computer, so the whole integration is a key pair, a pairing call, one grant endpoint and a `<RemoteDesktop>` element. [`examples/embed`](../examples/embed) is a complete site that does all of it, and the TypeScript samples below are copied from it.

This guide is for an app with its own accounts. If people sign in with their OpenDesk account and you only want a different interface, you don't need a project key or a backend: see [your own interface for an OpenDesk server](#your-own-interface-for-an-opendesk-server).

For a “My computers” button across many sites, [start with a static link](hosted-integrations.md). Compare all three options in the [integration quickstart](integration-quickstart.md) or give your assistant the [coding agent guide](agents.md).

## Run the example

You need [Bun](https://bun.sh), an OpenDesk server ([self-hosted](self-hosting.md) or on [Cloudflare](setup.md#hosted-on-cloudflare)) and a computer running the [host app](setup.md#the-host-app).

```sh
bun install
cd examples/embed
cp .env.example .env
```

Set `OPENDESK_URL` in `.env` to your server's address, then run `bun run key`. It prints an `OPENDESK_PROJECT_KEY=` line to add to `.env`, followed by the key's fingerprint and a proof to register as described below. After that, run `bun run start` and open `http://localhost:3000`. There are two demo users in [`src/accounts.ts`](../examples/embed/src/accounts.ts): `ada` has a paid plan and `grace` doesn't. The login is deliberately minimal, so don't copy it into a real product.

## What stays on your backend

- **The project's private key.** Whoever has it can see and control every computer paired with your project, so it belongs in a secret store and never in the browser bundle.
- **The plan check.** OpenDesk has no idea what your users pay for, it just trusts what you sign.
- **Which user owns which computer.** Use the same stable `sub` to register the computer and to issue viewer grants. The server checks this at socket admission and again before every session. Always derive it from the signed-in user on your backend. A project key can sign for any of its users.
- **Each computer's host key.** The browser uses it to check that it reached the real computer, and you get it from pairing.

## Register the project key

The server only lets a key be registered by someone who holds it, so you paste in a short proof signed with the private key instead of the public key. In your OpenDesk dashboard, open Settings and, under Projects, paste the proof from `bun run key` into **Key proof** and register the project. It's valid for five minutes and only on the server named in it. If it expires, run the command again: with `OPENDESK_PROJECT_KEY` already set, it keeps that key and prints a new proof. Don't share a proof, because anyone who has it in time can register your key under their own account.

On a new server, create the first account before allowing public traffic. Registration closes after the first account by default.

The project belongs to the account that registered it, so use one your team controls. Relay use by all your users counts against that account, and removing the project removes every computer paired with it.

Every computer shows the fingerprint of whoever was given access, something like `ABCD-EFGH-JKMN`. Publish yours where your users can compare it.

In your own code, a proof is one call, `signKeyProof(projectKey, serverOrigin, { ttlSeconds: 300 })` from `@opendesk/client/server`. Without the option it lasts two minutes.

## Pair a computer

People pair the installed Mac or Windows app with a code, using only their login on your site. They don't need an OpenDesk account. Give signed-in users a page with a field for the code, and show them these steps:

1. **Open OpenDesk on the computer to control.** If it asks for a server or shows a different one, enter `https://desk.example.com`, with your own server's address in its place. It has to be the server your backend uses, because a code only works there.
2. **Choose Show Code… under Pair with another app**, then confirm. Older versions of the app don't have this option and need an update.
3. **Enter the code on your page.** The app says when it's paired and shows your key's fingerprint.

The code works once and expires after five minutes. The app doesn't replace an expired code until the person asks for a new one. Only a project key can use it, so it can't add the computer to an OpenDesk account. Your page can't open this screen or read the code, because pairing has to start with someone at the computer.

The app belongs to one account or one project at a time, and account sign-in stays its default. Someone who already signed in has to choose **Unpair…** in the app's settings first, which also takes the computer out of that account.

### Pair from the command line

For a computer without the app, or to keep a second association beside it, build the command-line host. The `pair` command replaces the association in the selected settings directory, so choose a new directory for this project and reuse it when running the host.

```sh
cd host
go build -o opendesk-host ./cmd/opendesk-host
./opendesk-host pair --config-dir "$HOME/.example-desk" --server https://desk.example.com
./opendesk-host run --config-dir "$HOME/.example-desk"
```

While the first host command waits, enter its private `OPENDESK_PAIRING_CODE` on your project's page. It expires after five minutes, and the command then prints a new one. Once the command succeeds, run the last command.

### Claim the code

Both kinds of code work the same way. Your backend claims the computer with a token signed by the project key.

```ts
async function authorize({ projectKey, openDeskOrigin }: Config, userId: string): Promise<string> {
  const token = await signProjectToken(projectKey, { aud: openDeskOrigin, sub: userId });
  return `Bearer ${token}`;
}

export async function pairMachine(
  config: Config,
  userId: string,
  code: string,
): Promise<PairedMachine> {
  return claimPairing({
    serverUrl: config.openDeskOrigin,
    code,
    issuer: { key: config.projectKey.publicKey, kind: "project" },
    authorization: await authorize(config, userId),
  });
}
```

`aud` has to be your server's public origin, exactly as the server is configured with it. The result holds `machineId`, `hostKey`, `name` and `platform`, and you should store all four against the user. Take `hostKey` from this result and not from a later `GET /api/machines`, because `claimPairing` has checked it against a secret in the code that the server never sees.

That secret passes through your page and your backend, so don't log pairing codes. The server also allows 20 code lookups a minute for your whole project, which means you should limit your own pairing route per user before one person can use up everyone's allowance.

Your backend signs every grant, so a user can connect from any browser that's signed in to your app. Machines paired by a project trust nothing but its key, not even the OpenDesk server.

## Sign grants

A grant names one computer, one browser session key, what it may do and when it expires:

```ts
export function signViewerGrant(
  projectKey: SigningKey,
  { userId, machineId, viewerKey, access }: ViewerGrant,
): Promise<string> {
  return signGrant(
    projectKey,
    {
      sub: userId,
      aud: machineId,
      vk: viewerKey,
      perm: access === "control" ? ["view", "control"] : ["view"],
    },
    { ttlSeconds: 120 },
  );
}
```

The browser makes a new key pair for each session and gives you the public half as `viewerKey`, so a copied grant is useless without the private key that never left that tab. `sub` is your user id. It must match the user who registered the machine. The computer shows it during the session. A second viewer with the same `sub` can take over. Two minutes is plenty, since the SDK asks again when it needs to, and anything over five is refused.

On the page, `getGrant` calls your endpoint:

```tsx
<RemoteDesktop
  ref={desktop}
  serverUrl={openDeskUrl}
  machineId={machine.machineId}
  hostKey={machine.hostKey}
  getGrant={({ viewerKey }) => fetchGrant(machine.machineId, viewerKey, access)}
  viewOnly={access === "view"}
  onStateChange={follow}
  onError={explain}
/>
```

The component fills its parent, so give the parent a height. Once it has the keyboard, keys go to the remote computer until the user presses Ctrl+Alt+Shift+M.

On a phone, people tap, swipe, hold and pinch the picture as they'd expect. To let them type, add a button that calls `desktop.current?.openKeyboard()`, since browsers only show the keyboard from inside a tap. `onKeyboardChange` tells you when it opens and closes, and `pressKey` and `toggleModifier` on the same handle are for keys that phones don't have, such as Escape and Command. The dashboard's [`key-row.tsx`](../client/dashboard/src/screens/viewer/key-row.tsx) is a complete row of them.

To let people use a game controller, pass `gamepad="xbox"`, `"playstation"` or `"keyboard"` from a control of yours, and `null` to turn it off again. The first two need Windows with a driver that's already there, and `onGamepadChange` reports whether the computer has it. [The controller guide](gamepad.md) explains the difference.

## View-only access

Sign `perm: ["view"]` and the host ignores all input from that session, whatever the page does. The `viewOnly` prop on its own only stops the viewer from capturing the mouse and keyboard and from reshaping a Mac's virtual monitor, which is fine for a "just watching" toggle but isn't a restriction. If a user mustn't control a computer, decide that in your backend and don't take the browser's word for it, as the example does when it lets the user pick.

## Cut off access

When a subscription lapses, two things have to happen:

1. **Stop signing grants for that user.** Your endpoint refuses, so the browser can't open a new session or reconnect for long.
2. **End the sessions that are already running.** A running session never goes back to your endpoint. `DELETE /api/machines/:id/sessions` disconnects everyone from a computer, relayed or direct, and leaves it paired, so the user carries on where they were if they subscribe again.

```ts
export async function cutOffUser(
  config: Config,
  machines: MachineStore,
  userId: string,
): Promise<void> {
  const owned = machines.list(userId);
  await Promise.all(owned.map(({ machineId }) => endSessions(config, userId, machineId)));
}
```

Flip the plan flag first and then call this from your billing webhook. The request carries a project token for the user who paired the computer:

```ts
async function deleteAsProject(config: Config, userId: string, path: string): Promise<void> {
  const response = await fetch(new URL(path, config.openDeskOrigin), {
    method: "DELETE",
    headers: { authorization: await authorize(config, userId) },
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  if (!response.ok && response.status !== 404) {
    throw new Error(`OpenDesk answered DELETE ${path} with status ${response.status}`);
  }
}
```

**If the call fails**, `cutOffUser` throws and you have to assume sessions are still running. Retry until it succeeds, for example by failing the webhook so your billing provider sends it again, or by queueing a job. Repeating it is harmless.

**A grant you signed before the lapse stays valid until it expires**: two minutes in the example, five at most, plus a minute of clock tolerance. The viewer doesn't reconnect by itself after being disconnected this way, but someone who has altered the page could reuse an unexpired grant. Call `cutOffUser` a second time once that window has passed to close whatever they reopened.

A computer that has lost its connection to the OpenDesk server can't be told to disconnect, so a direct connection to it could carry on until someone ends it there.

To take a computer away for good, delete it with `DELETE /api/machines/:id` and the same kind of token, as the example's Remove button does. That ends sessions, makes earlier grants useless and tells the host to forget your key. A computer that's offline at the time keeps your key until someone removes it in the host's settings, though the server refuses it in the meantime.

If the private key leaks, remove the project in the dashboard, which drops all its computers. Then empty `OPENDESK_PROJECT_KEY`, run `bun run key` for a new one, register it and have people pair again. Anyone whose computer was offline should remove the old access in the host's settings.

## Reconnects

A session that has connected once comes back by itself after a drop, with up to ten tries spread over a little more than a minute. It calls `getGrant` again whenever its grant is close to expiring, so your endpoint should be cheap and safe to call repeatedly, and it's also where a lapsed plan gets noticed.

A session that never connected doesn't retry. It tries each network route in turn and then closes. It also stays closed after `access-removed`, `unauthorized`, `tampered`, `busy`, `replaced`, `host-stopped` and `unsupported-codec`, where trying again wouldn't help. Call `reconnect()` on the component's ref to start over. A reload or a new `connect()` makes a new viewer key, so never cache grants on your side.

## Content-Security-Policy

This is the whole policy the example needs:

```ts
export function contentSecurityPolicy(openDeskOrigin: string): string {
  const signalingOrigin = openDeskOrigin.replace(/^http/, "ws");
  return [
    "default-src 'none'",
    "script-src 'self'",
    "style-src 'self'",
    "img-src 'self' data:",
    `connect-src 'self' ${signalingOrigin}`,
    "base-uri 'none'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ].join("; ");
}
```

- `connect-src` needs your OpenDesk server as `wss:`. Pairing happens on your backend, so the page never calls its HTTP API.
- `img-src data:` is for the remote computer's cursor shapes. Without it people see a normal arrow.
- Video and input travel over WebRTC, which this policy doesn't govern, and the component's inline styles are set from script, so `style-src 'self'` is enough.

The page also has to be a secure context, which means HTTPS or `localhost`. Over plain HTTP on a LAN address the browser won't create keys and the session closes as `unsupported-browser`.

Keep third-party scripts off the page that shows the viewer. Any script running there can ask your endpoint for a grant as the signed-in user.

## Errors your users will see

When a session ends, `state.status` is `closed` and `state.reason` says why. The example turns each reason into a sentence in [`src/web/status.ts`](../examples/embed/src/web/status.ts).

| Reason                          | What happened                                                                                                | What helps                                       |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------ | ------------------------------------------------ |
| `grant-failed`                  | Your endpoint refused or failed. The error's `cause` is whatever `getGrant` threw                            | Show your own message, such as "plan has lapsed" |
| `server-unreachable`            | The server is down, or refused the grant before the socket opened (unknown computer, project removed, clock) | Check the server's address and your clock        |
| `host-offline`                  | The computer is off, asleep or not running OpenDesk                                                          | Wake it, then connect again                      |
| `access-removed`                | You ended the session, the computer was removed, or your project's access was removed on it                  | Connect again, or pair again if it was removed   |
| `unauthorized`                  | The computer refused the grant: it doesn't trust your key, or the grant was stale                            | Pair again, and check your server's clock        |
| `busy`                          | A different `sub` is connected                                                                               | Wait                                             |
| `replaced`                      | The same user connected somewhere else                                                                       | Connect again to take it back                    |
| `host-stopped`                  | Someone disconnected it at the computer                                                                      | Connect again                                    |
| `routes-failed`                 | No route got through, and `state.triedRoutes` lists why                                                      | Add a relay route on the server                  |
| `connection-lost`               | It dropped and didn't come back                                                                              | Connect again                                    |
| `capture-unavailable`           | The computer can't share its screen                                                                          | Allow screen recording there                     |
| `tampered`                      | The connection failed its signature check                                                                    | Try another network, and take it seriously       |
| `rate-limited`, `server-error`  | The server refused or failed                                                                                 | Wait a minute                                    |
| `unsupported-browser`, `-codec` | The browser lacks Ed25519 or H.264, or the page isn't secure                                                 | Update the browser, serve over HTTPS             |
| `viewer-left`, `internal`       | The page closed the session, or something unexpected broke                                                   | Connect again                                    |

Three warnings arrive through `onError` without ending anything: `playback-blocked` (the next click or key press starts the video), `sound-blocked` (the browser refused to play sound, so it's muted again) and `keyboard-lock-failed`. `onNotice` reports problems on the computer, such as `input-permission-missing`.

Pairing fails with its own codes, which the example maps to HTTP statuses: `invalid-code` (too short or mistyped), `pairing-not-found` (no computer is showing it), `pairing-expired`, `pairing-claimed` (someone else claimed it first, so tell the user to remove that access on the computer and pair again), `proof-failed` (wrong code, or the server changed the computer's identity) and `rate-limited`.

If your backend fails to store a computer it just claimed, delete it with `DELETE /api/machines/:id`, as the example does, or the computer stays paired with a site that doesn't list it. `claimPairing` checks by itself whether a claim went through when the answer gets lost. If the connection stays down, that check fails too, and trying the code again answers `pairing-not-found`. When the computer shows your project as paired anyway, ask the user to unpair it there and use the new code.

## An existing Bun backend with its own subscription check

If your app already knows who's signed in and whether they've paid, you only need one new endpoint plus somewhere to store the paired computers. `YourBackend` stands for the functions you already have:

```ts
export function desktopGrant<Subscription>(backend: YourBackend<Subscription>) {
  return async (request: BunRequest<"/api/desktop/:machineId/grant">): Promise<Response> => {
    if (request.headers.get("origin") !== backend.origin)
      return new Response(null, { status: 403 });
    const session = await backend.authenticate(request);
    if (!session) return new Response(null, { status: 401 });
    if (!backend.isSubscriptionActive(session.subscription)) {
      return new Response(null, { status: 403 });
    }
    const { machineId } = request.params;
    if (!(await backend.ownsMachine(session.userId, machineId))) {
      return new Response(null, { status: 404 });
    }
    const body = v.safeParse(Body, await request.json().catch(() => null));
    if (!body.success) return new Response(null, { status: 400 });
    const grant = await signGrant(backend.projectKey, {
      sub: session.userId,
      aud: machineId,
      vk: body.output.viewerKey,
      perm: ["view", "control"],
    });
    return Response.json({ grant });
  };
}
```

```ts
export function serve<Subscription>(backend: YourBackend<Subscription>, port: number) {
  return Bun.serve({
    port,
    routes: {
      "/api/desktop/:machineId/grant": { POST: desktopGrant(backend) },
    },
    fetch: () => new Response(null, { status: 404 }),
  });
}
```

The `Origin` check is what stops another site from using your user's cookie, so keep it unless your app already protects its state-changing routes. The project key loads from an environment variable:

```ts
export function readProjectKey(secret: string): Promise<SigningKey> {
  return signingKeyFromSeed(fromBase64Url(secret));
}
```

The whole file is [`samples/existing-backend.ts`](../examples/embed/samples/existing-backend.ts). If your backend isn't TypeScript, grants and project tokens are ordinary EdDSA JWTs, and [the protocol](protocol.md#tokens) lists their claims.

## Without React

`connect` from `@opendesk/client` takes a `<video>` for the picture and an element for input. You have to lay them out yourself and give the user a way to get the keyboard back:

```ts
export function openDesktop(container: HTMLElement, options: DesktopOptions): Session {
  const video = document.createElement("video");
  const input = document.createElement("div");
  Object.assign(video.style, { width: "100%", height: "100%", objectFit: "contain" });
  Object.assign(input.style, { position: "absolute", inset: "0" });
  input.setAttribute("role", "application");
  input.setAttribute("aria-label", "Remote screen. Ctrl+Alt+Shift+M releases the keyboard.");
  container.style.position = "relative";
  container.replaceChildren(video, input);
  releaseKeyboardOnShortcut(input);

  const session = connect({ ...options, video, input });
  session.on("state", (state) => {
    container.dataset["status"] = state.status;
  });
  session.on("error", (error) => console.warn(error.code, error.message));
  return session;
}
```

`releaseKeyboardOnShortcut` is in [`samples/without-react.ts`](../examples/embed/samples/without-react.ts). Call `session.close()` when you remove the view. The SDK's [README](../client/sdk/README.md) lists every option and event.

## Your own interface for an OpenDesk server

The [account SDK](../client/sdk/README.md#your-own-app-for-an-opendesk-account) handles account sign-in, browser keys, computer management and connections. The [plain TypeScript viewer](../examples/viewer) can also approve a new host. To try the viewer, create an account on a matching OpenDesk server and start the example.

```sh
bun install
cd examples/viewer
cp .env.example .env
```

Set `OPENDESK_URL` in `.env` to your server's address, run `bun run start` and open `http://localhost:3000`. Use Chrome, Edge or Firefox, because Safari refuses the server's secure cookie on `http://localhost`.

To handle host sign-in, serve your viewer at `/add` on the host's configured origin. [The example](../examples/viewer/src/web/main.ts) reads `location.hash` into memory and immediately removes it from the address bar. Never log this fragment or forward it to the server. After sign-in, call `const pending = await account.previewComputer(fragment)`, show the verified computer name and account email and wait for explicit consent. Call `pending.approve()` only on confirmation. Discard the request on cancellation or account change. An expired link requires a new sign-in from the host.

The viewer starts by creating a client.

```ts
export const desk = createAccountClient({
  serverUrl: process.env["OPENDESK_URL"] ?? location.origin,
  label: "My viewer",
  fetch: (url, init) => fetch(`${url.pathname}${url.search}`, init),
});
```

`desk.signIn()` and `desk.getAccount()` give you an account, `account.listMachines()` its computers, and `account.connect()` opens one in your own `<video>`:

```ts
const session = account.connect(machine, { video, input: screen, viewOnly });
```

The SDK makes a key for the browser, registers it after sign-in and signs the grants. [Its README](../client/sdk/README.md#your-own-app-for-an-opendesk-account) lists every method and error.

**The page has to reach the API on its own origin.** The server only accepts account requests from its public address, and its cookie is `SameSite=Strict`, so a page on another domain can't sign in. That leaves two ways to serve yours:

- **Next to the dashboard, for real use.** Run `bun run build` and let your reverse proxy serve `dist` from a path of the same domain. With Caddy, that's this block above `reverse_proxy` in `deploy/Caddyfile`, plus a volume that puts the files in its container:

  ```
  redir /viewer /viewer/
  handle_path /viewer/* {
    root * /srv/viewer
    file_server
  }
  ```

  Anything on that domain can act as whoever is signed in, so only put pages there that you trust as much as the dashboard. Send the [Content-Security-Policy](#content-security-policy) above with them.

- **Through a proxy of your own, while you develop.** `bun run start` serves the page and passes `/api` on with the server's address as `Origin`, which is what the `fetch` above is for. That skips the server's own check for requests from other sites, so [`src/api-proxy.ts`](../examples/viewer/src/api-proxy.ts) does the check itself. Keep both if you copy it. The viewer's WebSocket doesn't go through the proxy.

Creating accounts, confirming an email address and resetting a password stay in the dashboard, so keep it reachable.

### Serve the viewer on Cloudflare

The dashboard Worker already serves static files from `client/dashboard/dist`. To add the [account viewer example](../examples/viewer) at `/viewer/`, build both apps from the repository root and put the viewer files in that directory. Replace the example URL with the Worker's `PUBLIC_ORIGIN`.

```sh
bun run --filter @opendesk/dashboard build
OPENDESK_URL=https://desk.example.com bun run --filter @opendesk/example-viewer build
mkdir -p client/dashboard/dist/viewer
cp examples/viewer/dist/index.html examples/viewer/dist/main.js examples/viewer/dist/styles.css client/dashboard/dist/viewer/
```

Repeat the copy after each dashboard build, including in CI. The next [dashboard Worker deployment](setup.md#hosted-on-cloudflare) will include the viewer. Keep it out of the separate public site Worker. Only serve code you trust on the account origin.

Check that `/viewer/` loads **My computers** and both `/viewer/main.js` and `/viewer/styles.css` return their respective files. If you see the dashboard HTML there, check the asset paths. Keep `/machines` and `/add` on the dashboard for account management and host approval.

## Getting the packages

Your backend and your page need one package, `@opendesk/client`, and it isn't published to npm yet. Build it and pack it from a clone of this repository:

```sh
bun install
bun run --filter @opendesk/client build
cd client/sdk/dist
bun pm pack
```

That writes `opendesk-client-0.1.0.tgz`. Install the file in your app with `bun add /path/to/opendesk-client-0.1.0.tgz`, or `npm install` with the same path. A backend imports `@opendesk/client/server`, which has the signing functions and pairing, and a page without React imports `@opendesk/client`, or `@opendesk/client/account` when people sign in with their OpenDesk account.

The React component isn't in that file. `@opendesk/react` is a few source files in [`client/react/src`](../client/react/src) that import only React and `@opendesk/client`, so copy them into your app next to the installed package. They're TypeScript that imports with file extensions, so `tsc` needs `allowImportingTsExtensions`.
