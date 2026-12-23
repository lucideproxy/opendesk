# Security policy

Dididesk gives a browser control of a computer, so please report anything that could let the wrong person do that.

## Reporting a vulnerability

Report it privately through GitHub: open the [Security tab](https://github.com/lucideproxy/opendesk/security) and choose **Report a vulnerability**. Please don't open a public issue, pull request or discussion for it.

Say what an attacker needs to start with, what they get, and how to reproduce it, along with the commit you tested. Use your own computers and server while testing, and don't include real keys, pairing codes or recovery codes.

## Supported versions

There are no releases yet. Fixes go into the `main` branch.

## What we care most about

- Starting a session, or sending input, without a grant from an issuer the host trusts
- Sending input under a view-only grant
- A server or relay reading or changing what passes between viewer and host
- Keeping access after the host has removed it
- Pairing, recovery or enrollment that trusts a key nobody approved
- Reading another account's machines, projects or devices on a server

## Known limits

These are part of the design, and [the architecture document](docs/architecture.md#known-limits) explains them. Whoever serves the web page can change its code, an embedding backend can reach every computer paired with its project, and the server sees who connects to what. coturn relay credentials can't be revoked and last ten minutes, and relay use is charged to the account that owns the computer or project, whoever was connected. A report that shows one of them is worse than described is still welcome.

Dididesk hasn't had an independent security audit.
