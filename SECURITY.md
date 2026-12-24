# Security policy

OpenDesk gives a browser control of a computer, so please report anything that could let the wrong person do that.

## Reporting a vulnerability

Report it privately through GitHub: open the [Security tab](https://github.com/lucideproxy/opendesk/security) and choose **Report a vulnerability**. Please don't open a public issue, pull request or discussion for it.

Say what an attacker needs to start with, what they get, and how to reproduce it, along with the commit you tested. Use your own computers and server while testing, and don't include real keys, passwords or pairing codes.

## Supported versions

There are no releases yet. Fixes go into the `main` branch.

## What we care most about

- Starting a session, or sending input, without a grant from an issuer the host trusts
- Sending input under a view-only grant
- A server or relay reading or changing what passes between viewer and host
- Keeping access after signing out, or after being removed on the host or in the dashboard
- Pairing that trusts a key nobody approved, or a computer that accepts a browser from another account
- Reading another account's machines, projects or devices on a server

## Known limits

These are part of the design, and [the architecture document](docs/architecture.md#known-limits) explains them. Whoever controls an account or its server controls the computers paired from its dashboard. Whoever serves the web page can change its code, an embedding backend can reach every computer paired with its project, and the server sees who connects to what. coturn relay credentials can't be revoked and last ten minutes, and relay use is charged to the account that owns the computer or project, whoever was connected. A report that shows one of them is worse than described is still welcome.

OpenDesk hasn't had an independent security audit.
