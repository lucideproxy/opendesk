# OpenDesk for coding agents

Use this when you're adding OpenDesk to someone's app. Pick one path, read only the files listed for it, and finish with the checks at the end. The code to copy is in [the integration quickstart](integration-quickstart.md).

## Choose a path

Take the first one that fits:

1. **The user wants a button or a "My computers" page, on any number of sites.** Add [a link to `/machines`](integration-quickstart.md#link-to-the-dashboard) on their desk server. Stop there, since it needs no SDK, key or backend.
2. **People sign in with accounts on the desk server, but the user wants a custom interface.** Use [`@opendesk/client/account`](integration-quickstart.md#build-your-own-viewer-for-opendesk-accounts) on a page served from the desk server's own origin. If the page has to live on another domain, this path won't work, so go back to the link.
3. **The app has its own login and decides who gets access.** Use [a project key](integration-quickstart.md#connect-computers-to-your-own-accounts) with `@opendesk/client/server` on the backend and `@opendesk/client` or the React component on the page. If the app has no backend, it can't use this path.
4. **The user wants to change or extend the server itself.** Read [the custom server guide](custom-server.md) or [the branding settings](self-hosting.md#your-own-name-logo-and-links).

Ask the user only for what you can't find in their code: the desk server's origin, and which login the computers should belong to if the app has more than one.

## What to know first

- **Every deployment is separate.** A launch link can point to an existing server with the operator's permission. Cross-server sign-in and OAuth for partner apps aren't available. If a task depends on either, explain that limit.
- **`https://desk.example.com` is a placeholder.** Replace it with the origin the user gives you, and don't guess a live one.
- **`@opendesk/client` isn't on npm.** [Build and pack it from this repository](integration-quickstart.md#get-the-sdk). `@opendesk/react` is source you copy from [`client/react/src`](../client/react/src).
- **On the project path, people don't need an OpenDesk account.** In the Mac or Windows app they choose **Show Code…** under **Pair with another app** and enter the code on your signed-in page. [Copy these steps](embedding.md#pair-a-computer) next to the field, with the desk server's address, because a code only works on the server the app uses. Your page can't open that screen or fetch the code.
- **A host key identifies a computer.** The browser checks the connection against it, so it has to come from pairing or the user's account.
- **A grant is a short-lived signed permission** for one user, one computer and one browser session. It lasts at most five minutes.

| Import                     | Runs in                     | Main exports                                                                                           |
| -------------------------- | --------------------------- | ------------------------------------------------------------------------------------------------------ |
| `@opendesk/client`         | Browser                     | `connect`, `OpenDeskError`                                                                             |
| `@opendesk/client/account` | Browser, on the desk origin | `createAccountClient`                                                                                  |
| `@opendesk/client/server`  | Backend only                | `signingKeyFromSeed`, `fromBase64Url`, `signProjectToken`, `claimPairing`, `signGrant`, `signKeyProof` |

## Read only what you need

| Task            | Files                                                                                                                                                                                          |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Link            | [hosted-integrations.md](hosted-integrations.md)                                                                                                                                               |
| Account viewer  | [`desk.ts`](../examples/viewer/src/web/desk.ts), [`screen.ts`](../examples/viewer/src/web/screen.ts), [`main.ts`](../examples/viewer/src/web/main.ts)                                          |
| Project backend | [`existing-backend.ts`](../examples/embed/samples/existing-backend.ts), [`opendesk.ts`](../examples/embed/src/machines/opendesk.ts), [`cut-off.ts`](../examples/embed/src/machines/cut-off.ts) |
| Project page    | [`desktop.tsx`](../examples/embed/src/web/desktop.tsx) for React, [`without-react.ts`](../examples/embed/samples/without-react.ts) otherwise                                                   |
| Options, errors | [SDK README](../client/sdk/README.md), [error table](embedding.md#errors-your-users-will-see)                                                                                                  |
| Other languages | [Token claims](protocol.md#tokens)                                                                                                                                                             |

## Rules that keep it safe

- **Keep the project key on the backend.** It can open every computer in the project. Don't put it in client code, a public environment variable, a log or a commit.
- **Protect key generation.** `bun run key` prints a secret the first time. Use the project's secret-management workflow and keep its output out of transcripts. If no private channel is available, have the operator generate and store the key locally.
- **Take the user ID from the session.** Use the same permanent ID as `sub` when pairing and when signing grants. Never accept it from the request body.
- **Check before you sign.** The grant endpoint verifies `Origin`, the session, the plan and ownership of `machineId`, in every request.
- **Sign `["view"]` for view-only access.** The `viewOnly` option on `connect` doesn't restrict anyone by itself when your backend signs the grant.
- **Don't cache grants or log secrets.** Each session has a new viewer key. Pairing codes and the `/add` URL fragment are secrets too.
- **Never approve a computer for the user.** Show its name and the account, then wait for them to confirm.
- **Don't embed the dashboard in an iframe or proxy its login.** Never ask for an OpenDesk password on another site.
- **Leave production alone.** Don't deploy, register projects or remove computers unless the user asked for it.

## Prompts to copy

Replace the parts in angle brackets.

**Add a link**

```text
Read docs/agents.md in the OpenDesk repository. Add a "My computers" link to <page or component>
that opens <https://desk.example.com>/machines in a new tab. Match the existing buttons. Don't
add an SDK, an iframe or a backend route.
```

**Build a viewer for OpenDesk accounts**

```text
Read docs/agents.md in the OpenDesk repository and follow the account SDK path. Build a page that
will be served at <https://desk.example.com>/viewer/. List the signed-in user's computers and open
one in a <video>, view-only by default. Show a message for each closed reason. Start from
examples/viewer and leave adding computers to the dashboard.
```

**Add remote desktops to an app with its own login**

```text
Read docs/agents.md in the OpenDesk repository and follow the project SDK path. Our desk server is
<https://desk.example.com>. Sessions are checked in <file> and plans in <file>. Add a page and a
rate-limited route to pair a computer with the code from the OpenDesk app, a table for paired
computers, a grant endpoint and a viewer page. Use <users.id> as sub everywhere. End running
sessions when a plan lapses. Read OPENDESK_PROJECT_KEY from the environment and don't generate or
print it. Test every refusal.
```

**Review an integration**

```text
Read docs/agents.md in the OpenDesk repository, then review our OpenDesk integration against its
rules and checks. Don't change code. Report each problem with a file, a line and how someone could
use it.
```

## Verify before you finish

For every path, run the app's own type check and tests, and confirm you left no placeholder origin behind.

**Link:** it opens `/machines` on the right origin in a new tab, and carries no user data.

**Account viewer:** the page loads from the desk origin, a signed-out visitor can reach sign-in, and a signed-in one sees only their own computers.

**Project:** write tests for the grant endpoint with these results.

| Request                                          | Expected                              |
| ------------------------------------------------ | ------------------------------------- |
| Signed-in, paying owner                          | 200 and a grant whose `sub` is theirs |
| Wrong or missing `Origin`                        | 403                                   |
| No session                                       | 401                                   |
| Lapsed plan                                      | 403                                   |
| Someone else's `machineId`                       | 404                                   |
| A `viewerKey` that isn't 43 base64url characters | 400                                   |

Then confirm that no browser code imports `@opendesk/client/server`, build the frontend and search the output for `OPENDESK_PROJECT_KEY`. It shouldn't be there. [`samples.test.ts`](../examples/embed/test/samples.test.ts) shows how to test the endpoint without a real computer.

If you changed this repository, also run `bun scripts/check.ts format lint typecheck` and `bun run --filter @opendesk/example-embed test`. TypeScript samples in the [embedding guide](embedding.md) must match code in `examples`, and that test checks them.

When you report back, name the path you chose, the files you changed and the checks you ran. Say plainly if you haven't tested with a real computer, because mocked tests don't show that video or input works.
