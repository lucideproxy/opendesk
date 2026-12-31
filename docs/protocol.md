# OpenDesk protocol v1

This is the contract between the viewer SDK, the server and the host app. The schemas in `shared/protocol`, the signing code in `shared/grants` and the Go packages in `host/internal` all implement it. `shared/fixtures` holds vectors that both languages test against.

## Encoding

- Keys are Ed25519. Public keys are written as base64url of the raw 32 bytes, without padding.
- Signatures, MACs and challenges are base64url without padding. Challenges are 32 random bytes.
- IDs (`machineId`, `sessionId`, pairing ids) match `^[A-Za-z0-9_-]{16,64}$`.
- Times inside tokens are Unix seconds. Clock tolerance is 60 seconds.
- Signed tokens are compact JWS with `alg: EdDSA`, a fixed `typ`, and `iss` equal to the signer's public key. Verifiers must check `typ`, `alg`, `iss`, `aud`, `iat` and `exp`.
- Signaling messages are JSON text of at most 131072 bytes.
- HTTP bodies are JSON of at most 16384 bytes. Times in them are Unix milliseconds, and lists are plain arrays.
- `POST` answers 201 when it creates a pairing, device or project, and 200 otherwise. `DELETE` answers 204.

## Server configuration

`GET /api/config` needs no sign-in and returns what a client has to know before one: `name`, the ordered `routes`, `signup` (whether new accounts are allowed), `email` (whether the server sends mail) and `branding`.

`branding` holds `accent` (`#rrggbb`), `logo` (a path on the server), `helpUrl` (`https:` or `mailto:`) and `downloads` with `mac` and `windows` (`https:` links to installers). Each is `null` when the owner hasn't set it. Clients treat a missing `branding` as all `null`. On a server whose own origin is `http:`, its own links start with that instead.

When configured, `securityEvents` discloses `hashed` or `ip` logging before sign-in. An absent field means the feature is off or the server is older. `relayMetered: true` enables the allowance panel. Account-authenticated `GET /api/usage` returns the UTC `month` as `YYYY-MM`, `reservedSeconds` and `limitSeconds` for that account. A null limit means relay time is unmetered. Project credentials cannot read account usage.

Account clients send `x-opendesk-expected-user` with the ID of the account they opened. If another account is now signed in, the server rejects the management request or sign-out with 401. A project token cannot be combined with this header. Keep it intact through custom transports and proxies. Upgrade the server first because older servers ignore this optional header.

## Tokens

| `typ`                  | Signed by                 | Claims                                                                                                                               |
| ---------------------- | ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `opendesk-grant+jwt`   | An issuer the host trusts | `v: 1`, `iss`, `sub` (user id), `aud` (machineId), `vk` (viewer session public key), `perm` (`view`, `control`), `iat`, `exp`, `jti` |
| `opendesk-host+jwt`    | The host key              | `v: 1`, `iss`, `aud` (server origin), `mid` (machineId), `iat`, `exp`, `jti`                                                         |
| `opendesk-project+jwt` | A project key             | `v: 1`, `iss`, `aud` (server origin), `sub` (the project's own user id), `iat`, `exp`, `jti`                                         |
| `opendesk-key+jwt`     | A device or project key   | `v: 1`, `iss`, `aud` (server origin), `iat`, `exp`, `jti`                                                                            |

A token may live for at most 300 seconds. Verifiers reject a longer `exp - iat`. They don't remember `jti`, so a token can be used again until it expires. A repeated grant is of no use without the `vk` key, which has to sign the answer.

An issuer is either a `device` (the key of a browser or iPhone app where a dashboard user signed in) or a `project` (a backend that embeds OpenDesk). The host keeps its own list of trusted issuers. The server checks grants too, to turn away unwanted traffic, but the host's decision is the one that counts.

People compare keys by their fingerprint: the first 60 bits of the SHA-256 of the raw public key, written as 12 Crockford characters in groups of 4, like `ABCD-EFGH-JKMN`.

## Pairing

The installed host signs into an account in the system browser. It creates a five-character Crockford lookup and a fresh 32-byte random secret encoded as unpadded base64url. The host opens its configured origin at `/add#login=<lookup>.<secret>`. The browser removes the fragment before sign-in and keeps the request in memory, passing it through same-tab session storage only while confirming an email. Only the lookup goes to the server. Once authenticated, the user checks the computer and account before adding it. The host accepts only a verified device claim for this flow. The same proofs below bind the computer and the signed-in browser without giving the host a password or a reusable account cookie.

The explicit CLI `pair` command for project integrations shows a 20 character code in Crockford base32, printed as `XXXXX-XXXXX-XXXXX-XXXXX`. The first 5 characters are the lookup, which the server sees. The other 15 are a secret that the server never sees.

Input is normalized by uppercasing, removing spaces and dashes, and mapping `O` to `0` and `I` or `L` to `1`.

```
pairKey    = HKDF-SHA256(ikm = secret as UTF-8, salt = "opendesk.pair.v1", info = lookup, 32 bytes)
hostProof  = HMAC-SHA256(pairKey, "host\n" + machineId + "\n" + hostKey + "\n" + name + "\n" + platform)
claimProof = HMAC-SHA256(pairKey, "claim\n" + machineId + "\n" + hostKey + "\n" + issuerKey + "\n" + issuerKind)
```

1. The host picks a `machineId`, a lookup and a secret, then sends `POST /api/pairings` with a host token for that `machineId` as the bearer token. The server checks it against the `hostKey` in the body, so only the computer itself can register its `machineId`. The host gets a pairing id and a poll token.
2. The claimer sends the lookup to `POST /api/pairings/lookup` and checks `hostProof`, which proves the host key is genuine.
3. The claimer sends `issuerKey`, `issuerKind` and `claimProof` to `POST /api/pairings/:id/claim`.
4. The host polls `GET /api/pairings/:id`, checks `claimProof`, and pins the issuer. After a bad proof the host trusts nobody and starts again with a new `machineId`, code and pairing, because the server has already registered the old one.

When adding a computer to an account, send `{ lookup, expectedUserId }`. The server checks the user against the session cookie and returns `userId` with the preview. Reject a missing or different user before asking for approval. Send the approval as `{ expectedUserId, claim: { issuerKey, issuerKind, claimProof } }`. A changed session user returns 401 before the claim is written. The nested request also prevents older servers from accepting an approval without checking the account. Project integrations keep the original flat request.

A pairing lasts 5 minutes and can be claimed once. If someone else claims a code first, `claim` answers 409 and the claimer tells the user to remove that access on the host and pair again. A claimer that never got the answer to its own claim looks for the `machineId` and `hostKey` in `GET /api/machines` instead of claiming again. After pairing, the host shows who got access, with the fingerprint of the key.

## Registering keys

`POST /api/devices` takes `{ expectedUserId, device: { proof, label } }` from the dashboard and account SDK. It checks the cookie user before storing the browser key. The flat `{ proof, label }` request remains supported for older clients and has no account check beyond the session cookie. `POST /api/projects` takes `proof` and `name`. The proof is an `opendesk-key+jwt` signed by the key itself, and the server reads the key from it. A bad or expired proof answers 400. Without that, anyone could register someone else's project key first and lock its owner out. A backend prints its proof with a script, and its owner pastes it into the dashboard within 5 minutes.

## Signed-in browsers

The iPhone app counts as a browser everywhere in this section. A dashboard browser makes its key once and registers it after every sign-in. The registration belongs to that sign-in: the server admits the key while the sign-in lasts, and `GET /api/devices` lists only browsers that are signed in.

The server checks the grant of every `session.request` again. It has to be signed by the key that opened the socket, and that key still has to be signed in, or still be the project's. For a project, the grant’s `sub` must also match the machine’s registered project user at both socket admission and session request. Otherwise the server answers `session.reject` with `unauthorized` and the host hears nothing.

For a signed-in browser, the server adds `browser` to the `session.request` it passes on, with the browser's `key`, its `label` and `signedInAt`, the time of the sign-in in Unix milliseconds. A viewer can't add it itself, because the server drops fields that a viewer isn't allowed to send.

A host paired by a `device` admits a grant from a key it doesn't know yet when `browser.key` is the grant's issuer and the grant's signature is valid. It adds the key to its trusted issuers and announces it to the person using the computer. The key that did the pairing has no name yet, so it takes the `label` from its first session. A host paired by a `project` never does this, so there the server can't let anyone in.

## Removing access

A sign-in ends when the browser signs out, when `DELETE /api/devices/:key` removes it, when the account's password is reset, or when it expires. The server deletes the registration, closes that key's viewer sockets with 4001 and sends `server.revoked` to every host of the account. After an expiry that happens in the hourly cleanup.

The host drops an issuer in three cases, ends that issuer's sessions with `access-removed` and forgets its key:

- Someone removes it in the host's own settings.
- `server.revoked` names it.
- It's missing from `issuers` in `server.ready`, which lists every key the server would admit for this machine. This covers sign-ins that ended while the host was offline.

The host remembers when someone last removed access in its own settings, and refuses any key it doesn't know whose `signedInAt` isn't later than that. It can't go by the key alone, because one sign-in can register another key. A host that was paired by a `device` stays paired when its last issuer is gone, because its owner can always sign in again.

`DELETE /api/machines/:id/sessions` ends whatever is running on a machine without removing anyone's access. The server sends the host `server.disconnect` and closes the viewers' sockets with 4001. The host ends its session with `access-removed` and keeps its issuers. A site uses this when someone's subscription ends, together with refusing to sign new grants. It has to go through the host, because a direct connection keeps working without a viewer's signaling socket.

Close code 4001 on the host's socket means the machine itself was removed. The host ends every session, forgets all issuers and waits to be paired again. A 404 for its own `machineId` removes nothing, because a broken server can answer the same way. The host says that the server doesn't know it and tries again every few minutes.

### Removing a computer from the host app

When a user unpairs an account computer, the host forgets access locally and tries once to send `POST /api/host/retire`. This request needs a host bearer token with the audience set to the public server origin followed by `/api/host/retire`. A regular host token cannot authorize removal. The server checks the machine ID, key and account registration, disconnects the room and deletes the matching registration. It returns 204 on success. Project hosts cannot retire this way. If the server was unreachable, remove the stale entry in Machines.

### Replacing an offline computer

After approving a fresh installation, a signed-in user can choose to remove an old offline registration. `POST /api/machines/:id/replace` uses the new ID in the path. The body contains `expectedUserId`, the new `hostKey` and a `previous` object with the old `id`, `hostKey`, `name` and `lastSeenAt` from the machine list. Both registrations must belong to that user and run the same operating system. The server checks the old entry against the selection and refuses replacement if it is online or has changed.

The response is 202 with `{"status":"waiting"}` until the new host has connected, or 200 with `{"status":"replaced"}` after removal. The dashboard stops retrying after 12 seconds. Only the selected entry is removed. No access keys, grants or identifiers transfer between installations.

## Signaling socket

`GET /api/signal/:machineId?role=host|viewer`, upgraded to a WebSocket with the subprotocols `opendesk.v1` and `auth.<token>`. The server answers with `opendesk.v1` only. Hosts send a host token and viewers send a grant. A failed check is a plain HTTP 401, 403 or 404 before the upgrade.

A host can send `X-OpenDesk-Form-Factor` on the upgrade request. The host determines the category locally and sends only `laptop`, `desktop`, `all-in-one`, `mini` or `studio`. The server records the value when it admits the host. A missing or unrecognized value leaves the previous category in place. Viewer headers have no effect.

`GET /api/machines` includes the optional `formFactor` when known, even while the computer is offline. Use it for display only. It is self-reported and has no role in authentication or access control.

Either side may send the text `ping`, and the server answers `pong`. Hosts and viewers ping every 10 seconds. A computer that slept or changed networks finds out that way that its connection is gone. After 90 seconds without a ping the server treats the host as offline and stops paying for the viewer's relay, and closes that socket with 4002.

A viewer keeps its socket open for the whole session. When it closes, the server revokes that viewer's Cloudflare relay credentials, which can end a relayed connection. coturn has no way to revoke, so its credentials stop accepting new connections after 10 minutes instead.

| Message             | From         | To     | Fields                                                                                                                              |
| ------------------- | ------------ | ------ | ----------------------------------------------------------------------------------------------------------------------------------- |
| `server.ready`      | server       | both   | `role`, `machineId`, `hostOnline`, `routes`, `routeTimeoutMs`, and `issuers` for hosts                                              |
| `server.presence`   | server       | viewer | `hostOnline`                                                                                                                        |
| `server.revoked`    | server       | host   | `issuer`                                                                                                                            |
| `server.disconnect` | server       | host   |                                                                                                                                     |
| `server.error`      | server       | both   | `code`, `message`, optional `sessionId` and `attempt`                                                                               |
| `session.request`   | viewer       | host   | `sessionId`, `attempt`, `route`, `grant`, `challenge`, `video`. The server adds `iceServers`, and `browser` for a signed-in browser |
| `session.ice`       | server       | viewer | `sessionId`, `attempt`, `route`, `relayOnly`, `iceServers`                                                                          |
| `session.offer`     | host         | viewer | `sessionId`, `attempt`, `sdp`, `challenge`, `signature`                                                                             |
| `session.answer`    | viewer       | host   | `sessionId`, `attempt`, `sdp`, `signature`                                                                                          |
| `session.candidate` | both         | both   | `sessionId`, `attempt`, `candidate` or `null`                                                                                       |
| `session.reject`    | host, server | viewer | `sessionId`, `attempt`, `code`                                                                                                      |
| `session.end`       | both         | both   | `sessionId`, `attempt`, `code`                                                                                                      |

`iceServers` holds at most 16 addresses in total, because the host opens sockets for each of them. A host starts at most 30 sessions a minute with the same grant and rejects more with `internal`.

Receivers ignore messages for an unknown `sessionId` or an old `attempt`. The server does the same, so a late `session.end` for a failed attempt can't end the next one. A `server.error` about one request carries its `sessionId` and `attempt`. Without an `attempt`, as older servers send it, it counts for the current one. The exception is a `session.end` with `access-removed`, which ends the session whatever its `attempt`.

### Signed descriptions

```
"opendesk.sdp.v1\n" + kind + "\n" + machineId + "\n" + sessionId + "\n" + attempt + "\n" + challenge + "\n" + sdp
```

`kind` is `offer` or `answer`. The host signs offers with its host key over the viewer's challenge. The viewer signs answers with the `vk` key over the host's challenge. Each side verifies before it applies the description. The server must pass `sdp` through unchanged.

### Replacing a session

A host serves one session at a time. If the new viewer is the same user, it replaces the current session, but only after its answer signature has been verified. Otherwise the host rejects it with `busy`. Two device issuers are always the same user, because every device on a machine belongs to its owner. Two project grants are the same user when both the issuer and `sub` match.

The host remembers the last 64 viewer keys whose session it ended with `replaced` or `host-stopped`. A viewer that left or lost its connection counts as replaced once another key of the same user takes the session. The host answers a request with a remembered key with `session.end` and the same code, so a viewer that missed the message or was paused can't take the session back when it reconnects by itself. A viewer keeps its key while it reconnects, and makes a new one when the user connects again.

## Routes

The server sends an ordered list made of `direct`, `cloudflare` and `coturn`. The viewer tries them in order. When it had to settle for a later one, it starts with that one for the next ten minutes, then goes back to the order of the list. Every try is a new `session.request` with `attempt` increased by one and a new peer connection on both sides. A try that isn't connected after `routeTimeoutMs` is dropped.

On `cloudflare` and `coturn` the viewer uses `iceTransportPolicy: "relay"`. The host always uses `all`.

## Media and data channels

The host offers one H.264 video track, High or Constrained Baseline profile, packetization mode 1, and two data channels that it creates. A host whose owner shares its sound also offers one Opus track, described under [Sound](#sound).

| Label     | Settings                       | Content               |
| --------- | ------------------------------ | --------------------- |
| `control` | ordered, reliable              | JSON text             |
| `pointer` | unordered, `maxRetransmits: 0` | Binary, little endian |

Only the host creates data channels. It ends the session with `tampered` when a viewer opens one.

Control messages from the viewer: `key` (`code`, `down`), `text` (`text`), `button` (`button`, `down`, optional `x` and `y`), `wheel` (`dx`, `dy`), `release`, `settings` (`maxKbps`, `maxFps`, optional `size`), `viewport` (`width`, `height`), `sound` (`on`) and `ping` (`id`, `time`).

The viewer forwards keyboard auto-repeat as another `key` message with `down: true`, because operating systems don't repeat keys that software holds down. The host treats `down` for a key that is already held as a repeat. `release` lets go of every held key and button, and input continues to work afterwards.

`text` types 1 to 256 UTF-16 units as they are, whatever keyboard layout the host uses. On-screen keyboards need it, because they report characters and not keys. It can't contain control characters, so Enter and Tab are sent as `key`.

`settings` can be sent at any time. `size` has `maxWidth`, `maxHeight` and `keep`, and replaces the limits from the connection request. The host makes the picture smaller by itself when the bitrate or its encoder can't keep up, unless `keep` is `true`: then the size stays and frames are dropped instead. The frame rate is lowered where H.264 doesn't allow it, which at 3840 × 2160 is above 64 fps.

`viewport` is the size of the area where the viewer shows the picture, in CSS pixels, as integers from 1 to 16384. The viewer sends it as soon as the control channel opens and again whenever it changes. A Mac can fit a virtual monitor to the viewport. A Windows host can choose a supported mode of its primary display. Both require the host setting to be enabled and the grant to include `control`. Other hosts ignore the message.

Control messages from the host: `display` (`width`, `height`), `pong` (`id`, `time`), `stats` (`fps`, `kbps`, `encodeMs`), `notice` (`code`), `cursor-shape` and `cursor`.

Pointer packets:

| Kind     | Layout                                                                                                                 |
| -------- | ---------------------------------------------------------------------------------------------------------------------- |
| Absolute | `u8 1`, `u32 sequence`, `u16 x`, `u16 y`. 0 to 65535 covers the whole display                                          |
| Relative | `u8 2`, `u32 sequence`, `i32 totalX`, `i32 totalY`. Totals add up over the session, so a lost packet loses no movement |

The host drops pointer packets that are not newer than the last one, comparing sequences modulo 2^32. It ignores all input when the grant lacks `control`, and releases every held key and button when a session ends.

### Cursor

The viewer can draw the cursor itself, so the pointer moves without waiting for the video. It asks for this with `cursor: "local"` in the `video` part of `session.request`. The default is `"video"`, which keeps the cursor in the picture.

| Message        | Fields                                                                                                                                                                                      |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `cursor-shape` | `id`, `width`, `height`, `hotspotX`, `hotspotY` in display points, and `image`, a PNG in base64 of at most 49152 characters and 1024 pixels per side                                        |
| `cursor`       | `mode`: `shape` with the `id` to show and `displayWidth`, the display's width in points, `hidden` when no cursor is on the display, or `video` when the cursor is part of the picture again |

- The host sends each `cursor-shape` before the first `cursor` that uses it. Both sides remember the last 32 shapes sent, oldest dropped first, and the host sends a dropped shape again under a new `id`.
- Until the first `cursor` message arrives, the viewer assumes the cursor is in the video. A host that can't read the system cursor stays in that mode, and one that loses access mid-session puts the cursor back in the video and sends `video`.
- The host reports the real cursor position with absolute packets on the `pointer` channel. It sends them when the position changes, at most 60 times a second, and repeats the last one every 500 ms because packets can be lost.
- While the viewer controls the pointer in absolute mode, it shows the shape as its own mouse cursor. When it only watches, when the pointer is locked, or when the local pointer is outside the video, it draws the shape at the reported position.
- The viewer always draws a shape at the `width` and `height` from the message and clips it to the video. It scales both by the shown video width divided by `displayWidth`, and the host sends a new `cursor` when that width changes.

### Gamepad

A viewer can forward one game controller. It's off until the viewer asks, and the host ignores all of it when the grant lacks `control`.

| Message   | From   | Fields                                                                                                                          |
| --------- | ------ | ------------------------------------------------------------------------------------------------------------------------------- |
| `gamepad` | viewer | `layout`: `xbox`, `playstation` or `off`, and `sequence`, the number of the last gamepad packet sent, or 0 before the first one |
| `gamepad` | host   | `layout`: `xbox` or `playstation`, and `status`: `ready`, `driver-missing`, `unsupported` or `failed`                           |

- The host answers every layout except `off` with its status, and sends `failed` later when a controller stops working. It never sends `gamepad` to a viewer that didn't ask. An older host doesn't answer at all, so a viewer that hears nothing for 8 seconds treats the host as `unsupported`.
- `gamepad` puts every stick, trigger and button back to neutral, and the host then drops packets that aren't newer than `sequence`. A viewer sends its current layout again to let go of everything reliably. With the same layout the virtual controller stays plugged in.
- `off`, another layout and the end of the session unplug the virtual controller.

The state goes over the `pointer` channel, because a late packet is worth nothing once a newer one exists:

| Kind    | Layout                                                                                                                                     |
| ------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| Gamepad | `u8 3`, `u32 sequence`, `u32 buttons`, `u8 leftTrigger`, `u8 rightTrigger`, `i16 leftX`, `i16 leftY`, `i16 rightX`, `i16 rightY`, 19 bytes |

- Each packet holds the whole state. Its sequence is separate from the one of the pointer packets and compared in the same way.
- Bit `n` of `buttons` is button `n` of the W3C standard gamepad, from 0 to 17, where 17 is the touchpad button. Bits 6 and 7 stay 0, because those are the triggers. A packet with those or higher bits set is malformed.
- Sticks go from -32767 to 32767, and positive is right and down. A packet with -32768 is malformed.
- The viewer sends a packet when the state changes, at most every 8 ms, and repeats it every 100 ms. After 500 ms without a packet the host puts everything back to neutral, so nothing stays held when a tab freezes.

### Sound

A host offers sound only when someone turned it on at the computer. The offer then has a second media section after the video: one `sendonly` Opus track at 48 kHz in stereo. Without it the offer has no audio at all, so a viewer knows from the offer whether there is anything to listen to.

- The track stays silent until the viewer sends `sound` with `on: true` on the `control` channel, and the host captures nothing before that. `on: false` ends the capture. The last message wins, every new connection starts silent, and a viewer that wants sound back after a reconnect asks again.
- `view` is enough to listen, because sound is part of what the computer shows.
- When someone changes the sound setting at the computer, the host closes the connection without `session.end`. The viewer reconnects as after any lost connection, and the new offer follows the new setting.
- A viewer that doesn't know `sound` never sends it. It gets a track without packets and works as before. A viewer that rejects the audio section still gets the video. A host that offered no sound ignores the message.
- The viewer adds `stereo=1` to the Opus parameters of its answer before signing it, because browsers otherwise mix the sound down to mono.
- Sound and video belong to different media streams, so the browser doesn't hold the video back to match them.
- Packets hold 20 ms. During silence the host sends nothing, and the RTP timestamp keeps counting. The first packet after a pause has the marker bit set.
- The sound has a constant bitrate of 128 kbps. It takes no part in the congestion control of the video, has no `transport-cc`, and lost packets aren't sent again.

## Timing code

Test sources draw a row of 72 black or white cells at the top left. Each cell is `floor(width / 80)` pixels square. Bits are least significant first and white is 1: 32 bits of frame number, 32 bits of capture time in Unix milliseconds modulo 2^32, then 8 bits that are the XOR of the previous 8 bytes.
