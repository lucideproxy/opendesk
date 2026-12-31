# Offer OpenDesk from many sites

One deployment can serve thousands of launch pages. Give the dashboard and viewer a stable HTTPS address, such as `https://desk.example.com`. Put the same link on each site. Keep the account, computer list, approval and remote session on the dashboard's origin.

## Start with a link

```html
<a href="https://desk.example.com/machines" target="_blank" rel="noopener noreferrer">
  My computers · Powered by OpenDesk
</a>
```

This works with the current dashboard. Open a real browser tab outside any web proxy. The address bar should show the desk domain. The link carries no account data. A copied link opens the visitor's own account or asks them to sign in. Don't wrap the dashboard in an iframe or send a password, bearer token, host approval fragment or TURN credential to the launch page.

- **Download.** [Build the host](setup.md#the-host-app) with `OPENDESK_DEFAULT_SERVER=https://desk.example.com`. Sign the installers and publish them at stable download URLs. Set `MAC_DOWNLOAD_URL` and `WINDOWS_DOWNLOAD_URL` on the server. Existing registrations keep their chosen server.
- **Add a computer.** The host opens its own approval link on that domain. The user signs in, checks the computer and approves it. A static link to `/add` cannot substitute for the host's fresh request.
- **Connect.** Show the list on `/machines`. A bookmark to `/connect/<machineId>` still requires access to that computer. Prefer the list on public launch pages so they don't learn machine IDs.
- **Customize.** Start with [server branding](self-hosting.md#your-own-name-logo-and-links). For a custom picker or viewer, serve the [account client](embedding.md#your-own-interface-for-an-opendesk-server) on the desk origin. Keep the product name visible, for example “Lucide Remote · Powered by OpenDesk”.

A partner can link to an existing operator's server with its permission. A partner that needs separate accounts, branding and spend limits can run a dedicated deployment of the same code. A separate database has its own users and computers. A login on a different OpenDesk deployment does **not** carry over automatically.

## Two login choices on the same page

This section is a proposed extension. The current dashboard uses accounts local to its server.

1. **Sign in with OpenDesk** can use the local account flow now. If the goal is to use existing accounts from a central OpenDesk service, start on that service or add explicit federation later. Never collect the central account's password on a partner's site.
2. **Continue with Lucide** would open one Lucide identity service. Register the desk service once with one exact callback, regardless of the number of launch sites. Use [authorization code with PKCE](https://www.rfc-editor.org/rfc/rfc9700.html), a one-use state bound to the browser, and an [OpenID Connect](https://openid.net/specs/openid-connect-core-1_0.html) nonce. Validate the issuer, audience, signature and expiry. Exchange the code on the backend. Only resume a saved local destination. Never redirect to a launch domain supplied in a query.
3. Key the account link by issuer and a stable, pairwise subject. A new user can confirm creation of an account here. To merge into an existing account, prove control of both accounts and show which computers are affected. Never merge by email. A partner login should only unlock computers the owner explicitly chose to share with that identity.
4. For Lucide V3, put authorization on the account service. Require a fresh first-party sign-in there. The existing session lookup can identify the user, but reject limited, shared-origin and impersonated sessions for approval. Do not accept a bearer token copied from a mirror as proof of a fresh sign-in. A user on any mirror can still start the flow.

Keep the public launcher and the privileged identity service separate. If a network cannot reach the desk or identity service, the launcher cannot safely supply their privileges. Offer a clear connection error and a direct link.

## Other products and hosted access

For a launch link, no project key or origin allowlist is needed. A site that copies the button gets no callback, machine list or session. The link alone cannot identify a paying partner. Never use the referrer to assign spending or permissions.

For computers managed by a product, use a separate [project](embedding.md) for each independent operator. Every grant must use the same stable user ID as the machine registration. Keep signing keys on the backend. A project can sign as any of its own users, so keep personal accounts outside the project.

For future delegated access to personal computers, give each partner a registered backend and separate budget. Ask on the OpenDesk origin for one computer, view or control, and an expiry. Use a one-use ticket bound to that partner, the signed-in user, the selected computer, permissions and a fresh viewer key. Redeem and display the session on OpenDesk. Check approval again at signaling and each reconnect. Revocation must close live sessions on the host, including direct sessions. Ship this only after testing expiry, replay, account changes and revocation. A project signing key alone cannot give this guarantee.

## Relay and demo operations

Start with [direct connections and managed TURN](self-hosting.md#choosing-routes). Use a separate TURN key for each deployment. Check the share of sessions that actually relay, relay traffic by region, time to first frame and latency before adding servers. For the first region, try `direct,coturn,cloudflare` on a test deployment and compare the same networks with the managed baseline.

Keep a public demo separate from personal computers. If visitors need a sample desktop, give each an isolated, disposable machine with no secrets, restricted network egress and a short reset timer. Start view-only. Bootstrap the operator privately. Require verified sign-up or invitations, rate-limit sign-ups and credential requests, and set [relay budgets](self-hosting.md#relay-budgets) and provider alerts before opening access. A challenge such as [Turnstile](https://developers.cloudflare.com/turnstile/get-started/server-side-validation/) must be verified on the server. Challenge verification and disposable desktops need separate implementation.
