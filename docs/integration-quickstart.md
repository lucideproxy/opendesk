# Integration quickstart

Choose an integration based on where people sign in and who should manage their computers.

| You have                                                               | Use                                                             | You write                            |
| ---------------------------------------------------------------------- | --------------------------------------------------------------- | ------------------------------------ |
| One or thousands of launch pages, and users with accounts on your desk | [A link to `/machines`](#link-to-the-dashboard)                 | One `<a>` tag                        |
| The same accounts, but you want your own interface                     | [The account SDK](#build-your-own-viewer-for-opendesk-accounts) | A page on the desk server's origin   |
| Your own login, plans and users                                        | [The project SDK](#connect-computers-to-your-own-accounts)      | A backend endpoint and a viewer page |

Start with the link unless you know it isn't enough. If a coding agent is doing the work, give it [the agent guide](agents.md).

## Before you start

- **An OpenDesk server** at a stable HTTPS origin. Replace `https://desk.example.com` with its address. For a launch link, you can use an existing server with its operator's permission. To run your own, use [Docker Compose](self-hosting.md) or [Cloudflare Workers](setup.md#hosted-on-cloudflare) and create the first account before opening registration.
- **A computer to control**, running [the host](setup.md#the-host-app). The link and the account SDK use the installed app's **Sign In**. The project SDK accepts a code from **Pair with another app** on Mac or Windows, or from the command-line host.
- **[Bun](https://bun.sh) 1.4.4** and a clone of this repository, if you're using either SDK.
- **Go 1.27** only if building the command-line host. See [the host module](../host/go.mod) and [platform requirements](setup.md#the-host-app).

Each server manages its own accounts and computers. OpenDesk doesn't currently offer cross-server sign-in or an OAuth login for partner apps.

## Link to the dashboard

```html
<a href="https://desk.example.com/machines" target="_blank" rel="noopener noreferrer">
  My computers
</a>
```

Put the same link on every site. It needs no key, no SDK and no origin allowlist, because sign-in, the computer list and the session all stay on the desk server. Each visitor sees their own computers or a sign-in form.

Open the link in a new tab outside any proxy or iframe. Your page receives no information about the account or its computers. [Offer OpenDesk from many sites](hosted-integrations.md) covers downloads, branding and relay costs.

## Get the SDK

`@opendesk/client` isn't on npm yet, so build the package from the clone:

```sh
git clone https://github.com/lucideproxy/opendesk
cd opendesk
bun install
bun run --filter @opendesk/client build
cd client/sdk/dist
bun pm pack
```

Then install the file in your app:

```sh
bun add /path/to/opendesk/client/sdk/dist/opendesk-client-0.1.0.tgz
```

`npm install` takes the same path. For React, also copy [`client/react/src`](../client/react/src) into your app, as [the embedding guide](embedding.md#getting-the-packages) describes. The React component isn't in the package.

## Build your own viewer for OpenDesk accounts

The page must be served from the desk server's own origin, for example `https://desk.example.com/viewer/`. The sign-in cookie is `SameSite=Strict` and the server refuses account requests from other origins, so this can't run on a partner's domain.

```ts
import { createAccountClient, type Session } from "@opendesk/client/account";

const desk = createAccountClient({ serverUrl: location.origin, label: "My viewer" });

export async function openFirstComputer(
  video: HTMLVideoElement,
  input: HTMLElement,
): Promise<Session | null> {
  const account = await desk.getAccount();
  if (!account) {
    location.assign("/machines");
    return null;
  }
  const machines = await account.listMachines({ signal: AbortSignal.timeout(10_000) });
  const machine = machines.find(({ online }) => online);
  return machine ? account.connect(machine, { video, input, viewOnly: true }) : null;
}
```

You don't need a project key or a backend. The SDK makes a key for the browser, registers it and signs the grants. `viewOnly: true` also signs a grant without control, so remove it when people should be able to type and click.

[`examples/viewer`](../examples/viewer) is the complete version, with sign-in, a computer list and approval of new hosts. To try it on `localhost`:

```sh
cd examples/viewer
cp .env.example .env
bun run start
```

Set `OPENDESK_URL` in `.env` before the last command and use Chrome, Edge or Firefox. For real use, [serve the viewer alongside the dashboard](embedding.md#your-own-interface-for-an-opendesk-server) through your reverse proxy or [include it in the Worker assets](embedding.md#serve-the-viewer-on-cloudflare). The default dashboard build doesn't include a custom viewer.

## Connect computers to your own accounts

Your users never see an OpenDesk login. Your backend holds a project key and signs a short-lived grant each time a browser opens a computer.

### 1. Create and register the project key

From the root of the clone:

```sh
cd examples/embed
OPENDESK_URL=https://desk.example.com bun run key
```

Store the printed `OPENDESK_PROJECT_KEY` in your backend's secret store. In the dashboard, open **Settings**, find **Projects** and paste the proof within five minutes. Use an account your team controls, since your users' relay traffic counts against it.

### 2. Pair computers and sign grants on your backend

```ts
import {
  claimPairing,
  fromBase64Url,
  type PairedMachine,
  signGrant,
  signingKeyFromSeed,
  signProjectToken,
} from "@opendesk/client/server";

function setting(name: string): string {
  const value = process.env[name];
  if (!value) throw new Error(`set ${name}`);
  return value;
}

const serverUrl = new URL(setting("OPENDESK_URL")).origin;
const projectKey = await signingKeyFromSeed(fromBase64Url(setting("OPENDESK_PROJECT_KEY")));

export async function pairComputer(userId: string, code: string): Promise<PairedMachine> {
  const token = await signProjectToken(projectKey, { aud: serverUrl, sub: userId });
  return claimPairing({
    serverUrl,
    code,
    issuer: { key: projectKey.publicKey, kind: "project" },
    authorization: `Bearer ${token}`,
  });
}

export function signViewerGrant(
  userId: string,
  machineId: string,
  viewerKey: string,
): Promise<string> {
  return signGrant(projectKey, {
    sub: userId,
    aud: machineId,
    vk: viewerKey,
    perm: ["view", "control"],
  });
}
```

Call both from routes that already know who is signed in. Before signing a grant, check the request's `Origin`, the session, the plan and that this user owns `machineId`. [`existing-backend.ts`](../examples/embed/samples/existing-backend.ts) is a tested endpoint with all four checks, and it answers `POST /api/desktop/:machineId/grant`.

Save the `machineId`, `hostKey`, `name` and `platform` that `pairComputer` returns against the user. The browser uses `hostKey` to prove it reached the right computer, so always serve it from your own database.

### 3. Pair a computer

On Mac or Windows, select your OpenDesk server in the desktop app. Choose **Pair with another app** → **Show Code** and review the access warning. Enter the single-use code in your product while signed in there. Show the verified computer and account before confirming the claim. The desktop user does not need an OpenDesk account.

For Linux or an older desktop build without **Show Code**, run these commands in a clone on the computer to control.

```sh
cd host
go build -o opendesk-host ./cmd/opendesk-host
./opendesk-host pair --config-dir "$HOME/.example-desk" --server https://desk.example.com
./opendesk-host run --config-dir "$HOME/.example-desk"
```

`pair` prints `OPENDESK_PAIRING_CODE` and waits up to five minutes. Enter the code on your page, which passes it to `pairComputer`. When `pair` succeeds, `run` keeps the computer available. Use a new settings folder, because pairing replaces whatever the folder was attached to before.

### 4. Show the computer

```ts
import { connect, type Session } from "@opendesk/client";

type Computer = { machineId: string; hostKey: string };

async function fetchGrant(machineId: string, viewerKey: string): Promise<string> {
  const response = await fetch(`/api/desktop/${machineId}/grant`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ viewerKey }),
  });
  if (!response.ok) throw new Error(`No access to this computer (${response.status})`);
  const { grant } = (await response.json()) as { grant: string };
  return grant;
}

export function openComputer(
  { machineId, hostKey }: Computer,
  video: HTMLVideoElement,
  input: HTMLElement,
): Session {
  const session = connect({
    serverUrl: "https://desk.example.com",
    machineId,
    hostKey,
    getGrant: ({ viewerKey }) => fetchGrant(machineId, viewerKey),
    video,
    input,
  });
  session.on("state", (state) => {
    console.log(state.status === "closed" ? state.reason : state.status);
  });
  session.on("error", (error) => console.warn(error.code, error.message));
  return session;
}
```

Lay `input` over the video, and [give people a way to release the keyboard](embedding.md#without-react). This page can live on your own domain, but it needs HTTPS or `localhost`, and your [Content-Security-Policy](embedding.md#content-security-policy) has to allow `wss://desk.example.com` in `connect-src`. In React, use `<RemoteDesktop>` as [the embedding guide](embedding.md#sign-grants) shows.

When a user stops paying, refuse new grants and also [end the sessions that are running](embedding.md#cut-off-access). A running session never asks your backend again.

## Bind every request to one user

**With the project SDK**, `sub` in `signProjectToken` and in `signGrant` must be the same user ID. The server remembers who paired the computer and refuses a grant for anyone else with `unauthorized`. Use a permanent internal ID of at most 256 characters, not an email address that can change. Always read it from your session and never from the request body, because your project key can sign for any of its users.

**With the account SDK**, the user is the signed-in OpenDesk account, available as `account.user.id`, and the SDK sends it with each request so the server can catch an account switch. After a switch, call `desk.getAccount()` again and drop the old `account`. If you call `claimPairing` yourself with a browser key, pass `userId: device.userId`.

The two don't mix. A computer paired with your project doesn't open from someone's OpenDesk account, and your project key can't open a computer from a personal account.

## Check that it works

Run the examples' own tests first. They cover the grant endpoint and pairing against a real local server:

```sh
bun run --filter @opendesk/example-embed test
bun run --filter @opendesk/example-viewer test
```

Then check your own integration with a real computer:

1. **It connects.** The state reaches `connected` and you can see and control the screen.
2. **Another user is refused.** Sign in as someone else and request a grant for the first user's `machineId`. Your endpoint should answer 404.
3. **Another site is refused.** Repeat a valid grant request with a different `Origin` and expect 403.
4. **Cutting access works.** Lapse the plan during a session. The session should close and reconnecting should fail with `grant-failed`.
5. **The key stayed private.** Search your browser bundle for `OPENDESK_PROJECT_KEY` and for its value. Neither should be there.

Checks 2 to 5 apply to the project SDK. If a session closes, look up `state.reason` in [the error table](embedding.md#errors-your-users-will-see).
