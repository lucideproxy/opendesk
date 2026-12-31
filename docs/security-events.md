# Security events

OpenDesk can write a structured log line when someone signs in, signs up, starts viewing a computer or is given a route to it. It's meant for operators of a shared or public server who need to spot abuse and count users. It's off by default, and the lines only go to the server's own log. Clients and the dashboard never see them.

## Turn it on

Set `SECURITY_EVENTS` in `deploy/.env` or the portable server's `.env`, or in `vars` of your Wrangler configuration, then restart or redeploy.

| Value    | What it writes                                                        |
| -------- | --------------------------------------------------------------------- |
| `off`    | Nothing. This is the default                                          |
| `hashed` | Events with hashed user and account identifiers, without IP addresses |
| `ip`     | The same, plus the client's IP address where the table below says so  |

Any other value stops the server from starting. `hashed` means there's no address or name in the line. The hashes still follow one person across events, so treat the log as pseudonymous personal data.

## Events

| `event`                | `outcome`                                                         | Other fields                                                           |
| ---------------------- | ----------------------------------------------------------------- | ---------------------------------------------------------------------- |
| `auth.sign-in`         | `succeeded`, `unconfirmed`, `refused`, `rate-limited` or `failed` | `ip`, and `userHash` and `accountHash` when it succeeds                |
| `auth.sign-up`         | `succeeded`, `refused`, `rate-limited` or `failed`                | `ip`, and `userHash` and `accountHash` when it succeeds                |
| `viewer.admitted`      |                                                                   | `ip`, `userHash`, `accountHash`                                        |
| `session.route-issued` |                                                                   | `route`, `userHash`, `accountHash`                                     |
| `session.relay-limit`  |                                                                   | `userHash`, `accountHash` and the requested `route` on initial refusal |
| `events.suppressed`    |                                                                   | `suppressed`, the kind of event that reached its limit                 |

Every line also has `level` (`info`), `message` (`security event`) and `at`, a UTC time.

```json
{"level":"info","message":"security event","at":"2027-01-01T12:00:00.000Z","event":"auth.sign-in","outcome":"rate-limited","ip":"192.0.2.10"}
{"level":"info","message":"security event","at":"2027-01-01T12:00:04.000Z","event":"session.route-issued","route":"direct","userHash":"p5F…","accountHash":"p5F…"}
```

- **Sign-in.** `unconfirmed` is a correct password for an account whose email address isn't confirmed yet. `refused` covers a wrong password, an unknown address and a malformed request. `failed` is a server error.
- **Sign-up.** `succeeded` means an account was created, even if its email address still has to be confirmed. `refused` covers closed registration, invalid details and an address that already has an account. The visitor's answer doesn't change.
- **Viewer.** `viewer.admitted` means a browser or app with a valid grant joined a computer's signaling room. Opening the page again or reconnecting writes another line.
- **Route.** `session.route-issued` means the server gave a viewer connection details for `direct`, `cloudflare` or `coturn` and passed the request to the computer. It doesn't mean that video connected. A session that falls back to another route writes a line for each one, so don't read these lines as finished sessions or relay minutes.

- **Relay limit.** A refused reservation, a machine at its credential limit or a session cut short on renewal generates `session.relay-limit`. The event omits the IP address.

Requests from another origin, sign-out, password changes and resets, email confirmation, pairing and refused viewers aren't recorded. With account mail on, confirming an address also signs the person in, and that sign-in has no line of its own.

## Identifiers

`userHash` and `accountHash` are the hashes the server already uses for relay limits, and they're the same in every event. For someone with an account here the two are equal. For users of an [embedding project](embedding.md), `accountHash` is the project's owner and `userHash` is the project's own user. `userHash` is also the custom identifier on Cloudflare TURN credentials and part of the coturn user name, so you can match relay use to it.

They're SHA-256 without a secret. Account IDs are random, but the first account on a `SIGNUP=first` server always has the same hash, and someone who knows a project's public key can test guesses for its user names. Don't publish the hashes.

The lines never contain email addresses, names, account or computer IDs, session IDs, grants, tokens, passwords, headers or request bodies. The server's ordinary error lines are separate, are written in every mode, and can contain a computer's ID.

## IP addresses

The address comes from the same place as the rate limits: `CF-Connecting-IP` on Cloudflare, and the connection or your [trusted proxies](self-hosting.md#behind-your-own-reverse-proxy) when self-hosting. If `OPENDESK_TRUSTED_PROXIES` is too wide, visitors can choose the address you log. If it's missing, you log the proxy. Anything that isn't a plain IPv4 or IPv6 address is left out.

`session.route-issued` has no `ip`. Match it to `viewer.admitted` by `userHash`. The server doesn't put the address in its database. It travels with the viewer's connection until the room admits them and is then dropped.

## Limits

There's no line for a ping, a signaling message or a poll. In each minute, each server process or Worker isolate writes at most

- 300 lines for each combination of event and outcome,
- 60 of those for one source, which is an address block for sign-in and sign-up and a user for the others,
- one `rate-limited` line per address block.

The first line dropped for each combination writes one `events.suppressed` in that minute. Repeated `rate-limited` attempts from one address block count as dropped too. Counts are therefore a lower bound during an attack.

## Read the log

With Docker Compose, run these in `deploy`. They need `jq`.

Count distinct people who viewed a computer:

```sh
docker compose logs --no-log-prefix server | jq -Rr 'fromjson? | select(.event? == "viewer.admitted") | .userHash' | sort -u | wc -l
```

Count issued routes:

```sh
docker compose logs --no-log-prefix server | jq -Rr 'fromjson? | select(.event? == "session.route-issued") | .route' | sort | uniq -c
```

In `ip` mode, list the addresses with the most refused sign-ins:

```sh
docker compose logs --no-log-prefix server | jq -Rr 'fromjson? | select(.event? == "auth.sign-in" and .outcome == "refused") | .ip // empty' | sort | uniq -c | sort -rn | head
```

On Cloudflare, open the Worker's logs, filter on `event` and `outcome`, and count unique `userHash` values.

## Tell people and delete it soon

Use `hashed` unless you need addresses to act on abuse, and go back to it afterwards. Before turning on either mode on a public server, say in your privacy notice what you record, why, for how long and who can read it. For example:

> We log sign-ins, sign-ups and remote sessions with a pseudonymous identifier and your IP address to prevent abuse and count use. We delete these logs after 7 days. We don't log what's on your screen or what you type.

Remove the address from that text in `hashed` mode, and check which rules apply to you.

Keep the log for a few days, 7 at most unless you're investigating something, and limit who can read it. OpenDesk doesn't delete log lines itself, and deleting an account doesn't remove its earlier lines.

- **Docker Compose** keeps three files of 10 MB per service, which limits size and not age. On a quiet server that can be months. Use a log driver or collector that deletes by age, such as `journald` with `MaxRetentionSec=7day`.
- **Cloudflare** deletes Workers Logs by age, depending on your plan. Check the current period in [its documentation](https://developers.cloudflare.com/observability/pricing/). Logpush and other exports keep their own copies.
- **Backups and forwarded copies** need the same limit.
