# @opendesk/client

The OpenDesk viewer for browsers. It has no framework and ships five entry points:

| Import                     | Runs in                 | Use it to                                                                |
| -------------------------- | ----------------------- | ------------------------------------------------------------------------ |
| `@opendesk/client`         | Browsers                | Show a computer in a `<video>` and control it                            |
| `@opendesk/client/account` | Browsers                | Sign in to an OpenDesk server, manage its computers and open them        |
| `@opendesk/client/device`  | Browsers                | Keep a key for this browser and sign grants                              |
| `@opendesk/client/pairing` | Browsers, Bun, Workers… | Claim a computer with the code its host displays                         |
| `@opendesk/client/server`  | Bun, Node, Workers…     | Sign grants, project tokens and key proofs, preview and claim a computer |

It needs Ed25519 in WebCrypto and H.264 over WebRTC, which current Chrome, Edge, Safari and Firefox have.

## Show a computer

```html
<div id="screen"><video id="video"></video></div>
```

```ts
import { connect } from "@opendesk/client";

const session = connect({
  serverUrl: "https://desk.example.com",
  machineId,
  hostKey,
  getGrant: async ({ viewerKey }) => {
    const response = await fetch("/api/desk-grant", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ machineId, viewerKey }),
    });
    if (!response.ok) throw new Error("This account has no access");
    return response.text();
  },
  video: document.querySelector("#video"),
  input: document.querySelector("#screen"),
});

session.on("state", (state) => {
  if (state.status === "connected") console.log(state.route, state.relayed);
  if (state.status === "closed" && state.reason === "routes-failed") {
    console.log(state.triedRoutes);
  }
});
session.on("error", (error) => console.log(error.code, error.message));

session.close();
```

`machineId` and `hostKey` come from pairing. Store the host key yourself and never take it from a request that the OpenDesk server could change: it is what proves you reached the right computer. If the check fails, the session closes as `tampered` and does not retry.

`getGrant` gets a public key that is new for each session. It is called for every new connection and again when a grant is about to expire, so sign a fresh one every time. If it takes longer than 30 seconds, that attempt fails with `grant-failed`.

| Option     | Meaning                                                                            |
| ---------- | ---------------------------------------------------------------------------------- |
| `input`    | The element that takes mouse and keyboard, or `null`. Keep your toolbar outside it |
| `viewOnly` | Never send input, even when the grant allows control                               |
| `routes`   | The routes to allow, in order: `cloudflare`, `coturn`, `direct`                    |
| `settings` | `maxWidth`, `maxHeight`, `maxFps`, `maxKbps` and `keepSize`, described below       |

| Event      | Value                                                                              |
| ---------- | ---------------------------------------------------------------------------------- |
| `state`    | `connecting`, `connected`, `reconnecting` or `closed`, each with its details       |
| `stats`    | Once a second: round trip, frame rate, bitrate, loss, buffering, decode time, size |
| `display`  | The size of the picture the host sends                                             |
| `notice`   | A problem on the host, such as `input-permission-missing`                          |
| `error`    | An `OpenDeskError` with a `code`                                                   |
| `keyboard` | `open`, and the `modifiers` waiting for the next key                               |
| `gamepad`  | The chosen `mode`, whether a `controller` was found, and what the `host` answered  |
| `sound`    | `available`, when the computer shares its sound, and `muted`                       |

`on` returns a function that removes the listener.

`stats.dataUsage` holds `receivedBytes` and `sentBytes`, as the browser counted them for the whole session: video, sound, input and control messages, on direct and relayed paths, across automatic reconnects and routes that failed. It is `null` until the browser reports WebRTC transport or candidate pair counters.

`await session.readDataUsage()` takes a new reading, and still works after the session closed. Each connection is read once more as it closes, so the total includes what moved after the last `stats` event. Wait for it before you leave the page. If a browser refuses that last reading, up to about a second of traffic is missing.

```ts
session.close();
const usage = await session.readDataUsage();
if (usage) console.log(usage.receivedBytes.toLocaleString(), "bytes received");
```

These are measured bytes, but they aren't what a TURN provider bills. The browser sees only its own end and leaves out IP and UDP headers, TURN framing and connectivity checks. A relay counts at its own network edge, which can include the traffic between the relay and the host. Use the provider's analytics for invoices.

## Resolution, frame rate and bitrate

Pass `settings` to `connect`, or call `updateSettings` at any time to change them while connected. What you leave out stays as it was.

```ts
session.updateSettings({ maxWidth: 1920, maxHeight: 1080, keepSize: true });
session.updateSettings({ maxFps: 120, maxKbps: 50_000 });
```

| Setting                 | Starts at   | Meaning                                                                                            |
| ----------------------- | ----------- | -------------------------------------------------------------------------------------------------- |
| `maxWidth`, `maxHeight` | 3840 × 2160 | The largest picture to send. It keeps the shape of the screen, and a portrait screen swaps them    |
| `keepSize`              | `false`     | Keep that size and drop frames, instead of sending a smaller picture when the host is too slow     |
| `maxFps`                | 60          | From 1 to 240. The host's screen and encoder can be slower                                         |
| `maxKbps`               | 20,000      | From 250 to 100,000. The host sends less when the connection can't carry it, and never over 50,000 |

## Sound

A computer sends its sound only when someone allowed it there and the viewer turns it on. The SDK starts muted. The OpenDesk dashboard requests playback automatically for hosts sharing sound unless you muted that computer.

```ts
soundButton.addEventListener("click", () => session.setMuted(!session.sound.muted));
session.on("sound", ({ available, muted }) => {
  soundButton.hidden = !available;
  soundButton.ariaPressed = String(!muted);
});
```

Call `setMuted(false)` from a click. If the browser still refuses to play, the session mutes itself again and reports `sound-blocked`. [The sound guide](../../docs/audio.md) says how to allow it on the computer.

## Phones and tablets

Touch works on the input element without any setup:

| Gesture                | On the computer                         |
| ---------------------- | --------------------------------------- |
| Tap, or tap twice      | Click, double-click                     |
| Swipe                  | Scroll                                  |
| Hold and let go        | Right-click                             |
| Hold, then move        | Drag                                    |
| Pinch with two fingers | Zoom and move the picture, on the phone |

Typing needs a button of yours, because browsers only show the keyboard from inside a tap:

```ts
keyboardButton.addEventListener("click", () => session.openKeyboard());
escapeButton.addEventListener("click", () => session.pressKey("Escape"));
commandButton.addEventListener("click", () => session.toggleModifier("MetaLeft"));

session.on("keyboard", ({ open, modifiers }) => {
  keyRow.hidden = !open;
  commandButton.ariaPressed = String(modifiers.includes("MetaLeft"));
});
```

A modifier applies to the next key and then lets go. `pressKey` takes the same names as [`KeyboardEvent.code`](https://developer.mozilla.org/en-US/docs/Web/API/KeyboardEvent/code). Call `preventDefault()` on `mousedown` for buttons next to the keyboard, or tapping them closes it. `closeKeyboard()` closes it for you.

## Game controllers

A controller does nothing until you turn it on, and never with `viewOnly` or a grant without `control`:

```ts
controllerSelect.addEventListener("change", () => {
  session.setGamepad(controllerSelect.value === "off" ? null : controllerSelect.value);
});
session.on("gamepad", ({ mode, controller, host }) => console.log(mode, controller, host));
```

| Mode                    | On the computer                                                                              |
| ----------------------- | -------------------------------------------------------------------------------------------- |
| `xbox` or `playstation` | A virtual controller that apps can see. Needs Windows with a driver that's already installed |
| `keyboard`              | Key presses and mouse movement, on Windows and Mac. Apps don't see a controller              |
| `null`                  | Nothing                                                                                      |

`controller` is `connected`, `missing`, `unrecognized` or `blocked`, and `host` is `waiting`, `ready`, `driver-missing`, `unsupported` or `failed`. The SDK never switches modes by itself, so offer `keyboard` when `host` isn't `ready`. [The controller guide](https://github.com/lucideproxy/opendesk/blob/main/docs/gamepad.md) has the button table and the limits.

## Good to know

- **Virtual monitor:** when that setting is on in the Mac app, the Mac shares a separate screen that takes the shape of your `<video>`, so give it all the room you have. `viewOnly` sessions don't change its shape, and neither does a session whose input element is [`inert`](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Global_attributes/inert).
- **Games and 3D:** call `requestPointerLock()` on the input element and movement becomes relative.
- **System shortcuts:** put the input element in fullscreen and keys like Alt+Tab go to the host, in browsers with the Keyboard Lock API.
- **Your own shortcuts:** while someone controls the computer, keys pressed on the input element don't reach the rest of the page, so Escape won't close the dialog around it. To keep a shortcut, add a `keydown` listener with `capture: true` to the input element or one of its parents, and call `stopImmediatePropagation()`.
- **Shortcuts from a phone:** they press the keys of a US keyboard, so on a computer set to another layout some letters land on a different key. Typed text isn't affected.
- **HTTPS:** browsers need a secure page. On plain HTTP, except on localhost, `connect` and `openDevice` fail with `insecure-context`.
- **Content Security Policy:** allow your server in `connect-src`, and `data:` in `img-src` for the host's cursor shapes. Without `data:`, people see a normal arrow instead.
- **The host's cursor:** the SDK draws it at the size the host reports and clips it to the video, so a host can't draw over the rest of your page.
- **Reconnecting:** after a drop the session comes back by itself, with a growing delay between tries. The input element keeps its focus meanwhile, and keys pressed in that time are dropped. It stays closed when access was removed (`access-removed`), another viewer took over (`replaced`) or the host ended it (`host-stopped`).

## Your own app for an OpenDesk account

`@opendesk/client/account` is for a custom interface on an OpenDesk server where people have accounts. It signs in, lists the account's computers and connects to them, with the keys and grants taken care of:

```ts
import { createAccountClient } from "@opendesk/client/account";

const desk = createAccountClient({ serverUrl: "https://desk.example.com", label: "Wall display" });

const account = (await desk.getAccount()) ?? (await desk.signIn({ email, password }));
const [machine] = await account.listMachines();
const session = account.connect(machine, { video, input });

await account.signOut();
```

`connect` returns the same session as the `connect` above and takes the same options, except for the address, the computer and the grant. With `viewOnly` it also signs a grant without `control`, so the host ignores input.

| Method                              | What it does                                                                            |
| ----------------------------------- | --------------------------------------------------------------------------------------- |
| `desk.getServerConfig()`            | The server's name and routes, whether sign-up is open and whether it sends email        |
| `desk.getAccount()`                 | The account that's already signed in, or `null`                                         |
| `desk.signIn({ email, password })`  | Sign in                                                                                 |
| `account.getRelayUsage()`           | UTC month, reserved seconds and monthly limit in seconds. A null limit means unmetered. |
| `account.listMachines()`            | Every computer of the account, and whether it's online                                  |
| `account.renameMachine(id, name)`   | Rename a computer                                                                       |
| `account.endSessions(id)`           | Disconnect everyone from a computer and keep it paired                                  |
| `account.removeMachine(id)`         | Unpair a computer                                                                       |
| `account.previewComputer(fragment)` | Verify the host and return its details and an explicit approval action                  |
| `account.registerBrowser()`         | Register this browser's key and return its `Device`. `connect` does it when needed      |
| `account.signOut()`                 | Sign out, which also ends the sessions this browser has open                            |

`label` is the name people see for this browser in the dashboard and on the computer. To add a computer to the account, use `account.previewComputer(fragment)` and wait for the user to approve it. Reserve [`claimPairing`](#attach-a-computer-to-a-project) for project integrations. If you still use that method with a device code, pass `userId: device.userId` to bind both requests to that account.

**Cancelling:** every method that talks to the server, apart from `registerBrowser`, takes `{ signal }` last and rejects with the signal's reason. There's no timeout unless you pass one, such as `AbortSignal.timeout(10_000)`. To cancel a connection, close its session.

When `getServerConfig()` returns `signInOrigin`, direct the user there to sign in. When it returns `turnstileSiteKey`, render the Cloudflare widget with that key and action `login` on the dashboard origin. Pass its fresh response as `desk.signIn({ email, password, turnstileToken })`. Reset the widget after each attempt. The token is single-use and belongs only to that sign-in request.

**Errors** are `OpenDeskError`s. Signing in fails with `invalid-credentials`, or `email-unconfirmed` when the server is waiting for the person to open its email. The rest are `unauthorized` (nobody is signed in any more), `forbidden` (the page is on another origin), `not-found`, `conflict` (the account has too many browsers), `invalid-request`, `rate-limited`, `server-error` and `server-unreachable`. When `connect` can't get a grant, the session closes as `grant-failed` and the `cause` of its error is one of these.

When `desk.getServerConfig()` returns `relayMetered: true`, show the account's `getRelayUsage()` result separately from the viewer's live byte counters. Account requests include `x-opendesk-expected-user`. Preserve this header in custom proxies so an account switch in another tab causes a refusal instead of applying a change to the wrong account.

**Where the page has to be:** the sign-in is a cookie that only pages on the server's own origin can use. From anywhere else, pass a `fetch` that gets the requests there. It's called with a `URL` and a `RequestInit`, has to keep the cookies and send the server's address as `Origin`, and should respect `signal`. It isn't used for the viewer's WebSocket, which goes straight to `serverUrl` and works from any origin. [The embedding guide](https://github.com/lucideproxy/opendesk/blob/main/docs/embedding.md#your-own-interface-for-an-opendesk-server) shows both setups.

## Keys for one browser

The account client above does this for you. To do it yourself, on a page of the OpenDesk server where people are signed in:

```ts
import { connect } from "@opendesk/client";
import { openDevice } from "@opendesk/client/device";

const device = await openDevice(userId);
const registration = await fetch("/api/devices", {
  method: "POST",
  headers: { "content-type": "application/json" },
  body: JSON.stringify({
    expectedUserId: device.userId,
    device: {
      proof: await device.proveKey("https://desk.example.com"),
      label: "Work laptop",
    },
  }),
});
if (!registration.ok) throw new Error("Sign in again and check your server version");

const session = connect({
  serverUrl: "https://desk.example.com",
  machineId,
  hostKey,
  getGrant: ({ viewerKey }) => device.signGrant({ machineId, viewerKey }),
  video,
  input,
});
```

`openDevice` keeps one key per user in IndexedDB. The browser can sign with it but nobody can export it.

`POST /api/devices` ties that key to the current sign-in, so call it once after every sign-in. It's safe to repeat. A signed-in browser can connect to every computer in the account, and signing out takes that away and ends its running sessions. A proof is valid for one server only and expires after two minutes.

`GET /api/machines` lists the account's computers, each with its `id` and the `hostKey` to connect with. Show `device.fingerprint` to people, so they can compare it with the one the host lists for this browser.

## Add a computer to an account

Upgrade the server before updating the viewer. The new registration and approval requests require a server that checks the expected user. A preview on an older server reports `server-outdated`. After an account change, discard the previous preview and ask again on the new account.

Serve a page at `/add` on the configured host origin. When the host opens it, remove the private fragment from history immediately and keep it in memory through sign-in. Never log or send the fragment to your backend. Show both the verified computer and account to the user and wait for explicit approval.

```ts
const fragment = location.hash;
history.replaceState(null, "", "/add");
const account = await client.getAccount();
if (account && fragment) {
  const request = await account.previewComputer(fragment);
  if (confirm("Allow " + account.user.email + " to control " + request.machine.name + "?")) {
    await request.approve();
  }
}
```

The [custom viewer example](../../examples/viewer) handles signed-out users too. The request expires in five minutes. For integrations managing their own device registration, `prepareHostSignIn({ serverUrl, fragment, userId: device.userId })` from `@opendesk/client/pairing` returns the verified machine and an `approve(device.publicKey)` function.

## Attach a computer to a project

For project-based integrations, choose **Pair with another app** → **Show Code** on Mac or Windows, or run `opendesk-host pair`. The user signs in to your product and enters the short-lived code there.

On a backend with its own project key, `authorization` is sent as the `Authorization` header:

```ts
import {
  claimPairing,
  fromBase64Url,
  signingKeyFromSeed,
  signProjectToken,
} from "@opendesk/client/server";

const projectKey = await signingKeyFromSeed(fromBase64Url(process.env.PROJECT_SEED));
const token = await signProjectToken(projectKey, {
  aud: "https://desk.example.com",
  sub: userId,
});
const machine = await claimPairing({
  serverUrl: "https://desk.example.com",
  code,
  issuer: { key: projectKey.publicKey, kind: "project" },
  authorization: `Bearer ${token}`,
});
await saveMachine(userId, machine);
```

The seed is 32 random bytes that only your backend knows. Register its key once: print `await signKeyProof(projectKey, "https://desk.example.com", { ttlSeconds: 300 })` in a script and paste it into the dashboard within 5 minutes. After that, sign a grant for each session:

```ts
import { signGrant } from "@opendesk/client/server";

const grant = await signGrant(projectKey, {
  sub: userId,
  aud: machineId,
  vk: viewerKey,
  perm: ["view", "control"],
});
```

### Preview the computer first

`claimPairing` pairs at once. To show people which computer they're about to add, keep your own sign-in and use `prepareProjectPairing(serverUrl, authorization, input, signal?)`. It checks the host and returns `{ machine, claim(issuer, signal?) }`, and nothing is paired until your backend calls `claim`:

```ts
import { prepareProjectPairing, type ProjectPairing } from "@opendesk/client/server";

const waiting = new Map<string, ProjectPairing>();

export async function previewComputer(userId: string, code: string) {
  const token = await signProjectToken(
    projectKey,
    { aud: "https://desk.example.com", sub: userId },
    { ttlSeconds: 300 },
  );
  const pairing = await prepareProjectPairing("https://desk.example.com", `Bearer ${token}`, code);
  waiting.set(userId, pairing);
  return pairing.machine;
}

export async function confirmComputer(userId: string, machineId: string) {
  const pairing = waiting.get(userId);
  if (pairing?.machine.machineId !== machineId) throw new Error("Preview the computer again");
  waiting.delete(userId);
  const machine = await pairing.claim({ key: projectKey.publicKey, kind: "project" });
  await saveMachine(userId, machine);
  return machine;
}
```

Call both from routes that read `userId` from your own session, and send the browser only `machine`. The user is fixed by the token's `sub` when you prepare, and `claim` can't change it, so never look up a waiting pairing by an ID from the request alone. Remove entries that nobody confirmed after five minutes, when the code expires.

- **Token lifetime:** `claim` reuses the token from the preview. Tokens last two minutes unless you set `ttlSeconds`, and a claim after that fails with `unauthorized`.
- **Several backend instances:** the prepared pairing holds the code and token in memory and can't be stored. Send both requests to the same instance, or keep the code in your server-side session, prepare again when the user confirms and check that `machineId` and `hostKey` haven't changed.
- **Cancelling:** the signal you prepare with covers the preview only. Pass `claim` its own. The computer may still be paired when you cancel a claim that was already sent.
- **Codes only:** `input` is the code from **Pair with another app** or `opendesk-host pair`. The sign-in links that the installed apps open are for OpenDesk accounts and fail with `invalid-code`.

### When pairing fails

A wrong code and a server that changed the host's key both fail with `proof-failed`, and nothing is claimed. `pairing-claimed` means that someone else used the code first, so ask people to remove that access on the computer and pair again with a new code.

## Develop

```sh
bun run typecheck
bun run test
bun run test:browser
bun run test:package
```

`test:browser` needs Google Chrome. `test` also runs the real server from `server/core`. Inside this repository the package is used straight from `src`. `test:package` builds the package, installs it in an empty project and checks that it works there. `build` writes a complete npm package to `dist`, so publish that folder and not this one.
