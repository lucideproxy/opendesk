# Contributing

Security problems go through [the security policy](SECURITY.md) and not a public issue.

## Setup

You need [Bun](https://bun.sh) 1.4.4 and the Go version in [`host/go.mod`](host/go.mod). Building and testing the macOS host also needs a Mac with the Xcode command line tools.

```sh
bun install
bun run check
```

`bun run check` is what CI runs, apart from the macOS app build and the browser tests. The first run downloads the Go linters. To run part of it, name the tasks:

```sh
bun scripts/check.ts lint typecheck
bun run format
```

`lint:windows` and `vet:windows` check the Windows host from any system. Its tests need Windows, where `go test ./...` in `host` runs them. The ones that press real keys and move the real mouse only run with `OPENDESK_LIVE_INPUT=1`. The Windows clipboard test replaces the clipboard and requires `OPENDESK_LIVE_CLIPBOARD=1`. Tests that capture the desktop or wake the display require `OPENDESK_LIVE_SCREEN=1`, even in a binary compiled with the `screencapture` tag. Enable these only on a disposable desktop.

On a Mac with Xcode 26, `format:swift`, `test:ios` and `build:ios` cover the iPhone app. Its protocol and account code is a Swift package in `client/ios/OpenDeskKit`, so `swift test` runs most of it without a simulator. The tests that talk to a real server and host are skipped unless you point them at one.

Tests that need Google Chrome are separate:

```sh
bun run --filter @opendesk/client test:browser
bun run e2e
```

To work on the dashboard against a local Worker, copy `server/worker/.dev.vars.example` to `server/worker/.dev.vars` and fill it in, with `PUBLIC_ORIGIN` set to Vite's address, `http://localhost:5173`, because the server refuses sign-ins from any other origin. Build the dashboard once, since the Worker won't start without it, then run the last two commands side by side:

```sh
bun run --filter @opendesk/dashboard build
bun run --filter @opendesk/worker dev
bun run --filter @opendesk/dashboard dev
```

## Code

- **No code comments**, in any language. Use names that carry the meaning, and split a function when it needs explaining. The only exceptions are directives a compiler reads, such as `//go:build`, the cgo preamble and the tools version of a Swift package, and `bun scripts/no-comments.ts` enforces this.
- **Small files with one job**, with no options nothing uses yet. Errors are wrapped with context and never swallowed.
- **Tests that would fail** if the behaviour broke. Don't skip or weaken one to get a pass.
- **The protocol comes first.** A change to what goes over the wire starts in [`docs/protocol.md`](docs/protocol.md), then the schemas in `shared/`, then fixtures (`bun run fixtures`), so Go, TypeScript and Swift can't disagree.
- **Original code only.** Contributions are under [Apache-2.0](LICENSE), so don't copy from GPL projects or anything you can't license that way.

## Documentation

Edit the Markdown in [docs](docs/index.md) or the [SDK README](client/sdk/README.md). Register new pages in [the guide catalog](client/site/prerender/guides.ts). Run `bun run --filter @opendesk/site dev` and open `/docs/` on the printed local URL.

Build with `OPENDESK_SITE_DOMAIN=desk.example.com bun run --filter @opendesk/site build`, replacing the domain with the public site hostname. The HTML, Markdown, search index, `llms.txt` and `llms-full.txt` all come from the same sources. Run `bun run --filter @opendesk/site test` to check links, anchors and agent exports.

## Commits

Use [Conventional Commits](https://www.conventionalcommits.org), with the area as the scope where one fits:

```
feat(host): add Windows capture
fix(server): refuse expired pairing codes
docs: explain view-only grants
```

Keep each pull request to one change, and say how you tested it, including anything you couldn't test.
