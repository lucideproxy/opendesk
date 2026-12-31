# Architecture

OpenDesk is a host app on the computer being controlled, a viewer in the browser or on an iPhone, and a small server that introduces the two. Video and input travel over WebRTC and never pass through that server. The host makes the final decision about who gets in. For a computer paired from the dashboard it believes the server about who is signed in to your account, and for one paired by an embedding site it believes nobody but that site. The exact formats are in [the protocol](protocol.md).

```
Browser or iPhone app ── WebSocket ──▶ Server ◀── WebSocket ── Host app
         │                         accounts, pairing,              │
         │                         signaling                       │
         └──────── WebRTC video and input: relay or direct ────────┘
```

## The pieces

| Folder                       | What it is                                                                                   |
| ---------------------------- | -------------------------------------------------------------------------------------------- |
| `host/`                      | Go app for the controlled computer: captures the screen, encodes H.264, injects input        |
| `client/sdk`, `client/react` | The viewer as plain TypeScript, and a thin React wrapper                                     |
| `client/dashboard`           | The web app for people who use OpenDesk directly                                             |
| `client/ios`                 | The iPhone and iPad app: the same viewer and account logic, written in Swift                 |
| `server/core`                | The API, accounts and signaling, with storage, sockets and relays behind swappable pieces    |
| `server/worker`              | `server/core` on Cloudflare Workers, with D1 and one Durable Object per computer             |
| `server/selfhost`            | `server/core` on Bun, with SQLite and rooms in memory                                        |
| `shared/protocol`, `grants`  | Message schemas and signing code, with fixtures that the Go, TypeScript and Swift tests read |
| `deploy/`                    | Docker Compose, Caddy and coturn                                                             |

Both servers are the same code with different plumbing, and one contract test suite runs against each, so behaviour can't quietly drift between the hosted and self-hosted versions.

## Connecting

1. **The host waits.** It keeps a WebSocket open to the server, signed in with its own key.
2. **The viewer gets a grant.** The dashboard and the iPhone app sign one with a key they made when you signed in, and an embedding site asks its backend for one.
3. **The server introduces them.** It checks the grant well enough to turn away unwanted traffic, hands both sides relay credentials, and passes their messages along.
4. **The host decides.** It checks that the grant comes from a key it trusts, and both sides sign their session descriptions so that neither can be swapped out in transit.
5. **Media flows.** The host offers one video track and two data channels, one reliable for keys and clicks and one lossy for mouse movement, because a late pointer position is worth less than the next one.

The server hands out an ordered list of routes: a direct connection, Cloudflare TURN, or your own coturn. The viewer gives each a few seconds and remembers for ten minutes what worked. Direct comes first by default because it has the least delay and costs no relay traffic, and the relays take over on networks that block it, after about four seconds. Both sides learn the other's IP address that way. Listing a relay first keeps the viewer's address from the controlled computer, at the price of some delay, but not the other way round, because the computer still offers the viewer every address it has. coturn is the relay you can run yourself, serving TURN over TLS on your own domain.

The video plays in an ordinary `<video>` element with the jitter buffer turned as low as the browser allows. The iPhone app shows each frame as soon as it's decoded. Both draw the remote cursor themselves, so the pointer doesn't wait for the video.

## Who is trusted with what

The host keeps a list of **issuers**, the public keys allowed to sign grants for it. An issuer is either a browser or iPhone app where a dashboard user signed in, or a **project** key held by a backend that embeds OpenDesk. Nothing else can start a session. How a key gets onto the list depends on who paired the computer.

- **Sign-in adds the first browser.** The host creates a five-character lookup and a fresh 32-byte secret, then opens a five-minute browser link with both in the URL fragment. The dashboard removes the fragment, checks the host proof and asks the user to confirm the computer and account. The API checks the expected account at lookup, browser registration and approval. It receives the lookup and proofs. The secret stays with the host and browser. The separate CLI project flow uses a 20-character code for a backend with its own accounts. See [the protocol](protocol.md#pairing).
- **On a computer paired from the dashboard, signing in is enough.** Every browser and every iPhone makes its own key and registers it when you sign in. With every request, the server checks that the grant's key belongs to a live sign-in of the account that owns the computer and names that key to the host, which adds it to its list. Your password is therefore what protects the computer.
- **On a computer paired by a project, only the project's key counts.** The host ignores what the server says about anyone else, so breaking into the OpenDesk server doesn't open that computer.
- **The viewer knows the host's key.** The dashboard gets it from your account, and an embedding site from its own pairing call. The iPhone app keeps the first key it gets for each computer, so the server can't swap it later. An offer that isn't signed by that key is refused as tampered, which keeps relays and anyone on the network out of the connection.
- **Grants are narrow.** Each names one computer, one viewer session key and the permissions, and lives for at most five minutes. Stealing one isn't enough, because the viewer also has to sign with the session key.
- **View-only is enforced on the host**, which ignores input from a grant without `control`.
- **The people at the computer can see.** The host names who has access with a key fingerprint, announces new ones, and shows when someone is connected.

A browser's access ends with its sign-in. Signing out, removing the browser in the dashboard, or resetting the password ends the sign-in, and the server tells the host to drop the key and cut its sessions. A sign-in that runs out can't start another session, and the host hears about it within the hour. A host that was offline catches up when it reconnects, because the server then lists the keys that are still signed in. Removing a browser on the computer itself works without the server. From then on, the host lets in only the browsers already on its list and those that signed in after the removal, because a browser can make a new key without signing in again.

Access can stay while sessions end. A site whose user stops paying refuses to sign new grants and asks the server to disconnect the computer, which reaches the host because a direct connection doesn't depend on the viewer staying connected to the server.

## Known limits

**Whoever controls your account or your server controls the computers paired from the dashboard.** A stolen password is enough to get in, and so is a break-in at the server, because the host believes it about who is signed in. The host names every new browser, but by then it has access. Self-hosting moves that trust to you, and computers paired by a project trust its backend instead.

**Whoever serves the web page can change its code.** The signatures protect you from a compromised relay, and they do nothing against a compromised dashboard or embedding site. A changed page can use the keys your browser holds, ask for grants as you, watch the screen and type. Self-hosting moves that trust to you. The dashboard sends a strict Content-Security-Policy and loads no third-party scripts, which lowers the chance of this but doesn't remove it. The iPhone app runs the code you built, so this doesn't apply to it, though the server still decides who is signed in.

- **An embedding backend can reach every computer paired with it.** It holds the project key and supplies each host key to its pages, so its users trust it completely.
- **The server sees metadata.** It knows accounts, computer names, who connects to what and from where, and it can refuse service. A relay sees encrypted traffic and IP addresses, a direct connection shows each side the other's address, and even through a relay the viewer is told the computer's addresses.
- **A grant is checked when a session starts.** Letting it expire doesn't end a running session. Something has to end it or remove the access.
- **Ending sessions doesn't cancel grants.** A grant that was signed earlier and hasn't expired can start a new session, which only a page altered to reuse it would do.
- **Ending sessions needs the computer to be listening.** One that has lost its connection to the server can't be told, so a direct connection to it could carry on.
- **A computer that's offline when it's deleted keeps the old key** until someone removes it in its settings. The server refuses it in the meantime.
- **coturn credentials can't be revoked.** They expire ten minutes after they're issued, and until then they can open relay connections even if the session is over. Cloudflare's are revoked when the viewer disconnects. Either kind gives relay bandwidth and no access to any computer.
- **Relay use is charged to the owner.** It counts against the account that owns the computer or project, not the grant's `sub`, so one user of an embedding site can use up the allowance for all of them.
- **Keep setup links private.** Anyone who gets a valid sign-in link or project code can try to claim the computer before you do. Check the name and account before approving. If someone else got in first, remove their access on the computer.
- **The computer itself is trusted.** Someone who already controls it, or the account the host runs under, is outside what OpenDesk defends against.
- **None of this has been independently audited.**
