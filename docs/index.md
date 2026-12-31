# OpenDesk docs

Control your own computers from a browser, run a server, or add remote access to your app.

## Get started

- [Connect a computer](setup.md) Install the host, sign in and start your first session.
- [Integrate OpenDesk](integration-quickstart.md) Choose a dashboard link, account SDK or project SDK.
- [Self-host a server](self-hosting.md) Configure a domain, accounts and TURN relays.
- [Use a coding agent](agents.md) Give your agent a focused brief and checks to run.

## Give your agent the docs

Start with the [agent guide](agents.md) for a specific integration. On the docs site, `/llms.txt` lists the Markdown files. Use `/llms-full.txt` when your agent needs the full reference.

```text
Read docs/agents.md in the OpenDesk repository and inspect my app's existing login.
Recommend the simplest OpenDesk integration that fits.
Explain where credentials stay, then test access with two different users.
```

## Explore the SDK

The [TypeScript client](../client/sdk/README.md) connects to a computer, reports live statistics and handles reconnects. The [embedding guide](embedding.md) covers the React viewer and the backend that signs each grant. For many launch domains, [one link to the dashboard](hosted-integrations.md) may be enough.

OpenDesk is in preview. Read the [architecture and trust model](architecture.md) before opening a server to other users.
