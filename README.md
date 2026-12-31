# OpenDesk

Open-source remote desktop that runs in the browser and on your iPhone. Control your own computers through Cloudflare Workers or your own server, or embed the viewer in your product.

Video and input go over WebRTC, through a relay or straight between the two machines, and never through the OpenDesk server. Any browser or phone signed in to your account can connect to your computers, so your password and your server are what protect them. [The architecture document](docs/architecture.md#who-is-trusted-with-what) says who is trusted with what.

## Status

OpenDesk is under active development and isn't ready for real use yet.

- The desktop app runs on macOS and Windows. The [Linux host](docs/linux.md) runs from the command line on X11. Hardware coverage is limited.
- The iPhone and iPad app is new too, and has only run in Apple's simulator so far.
- It hasn't had an independent security audit.
- There are no releases and nothing is published to npm, so you build from source.

## Quick start

All three uses need the repository, [Bun](https://bun.sh) 1.4.4, and a computer running the host app.

```sh
git clone https://github.com/lucideproxy/opendesk
cd opendesk
bun install
```

### The host app

1. Set up [your own server](docs/self-hosting.md) or [the Cloudflare Worker](#hosted-on-cloudflare). When upgrading, deploy the matching API and dashboard together before installing the new host. Reload any open dashboard tabs. Computers already on the account stay registered.
2. Install the host on the computer you want to control. Enter the dashboard address if prompted, then choose **Sign In**. Sign in or create an account in the browser. Check the computer name and account email, then choose **Add computer**. Only approve sign-ins you started yourself.
3. On your other device, open the same dashboard, sign in to the same account and select the computer to connect. The host keeps running when you close its window. Look in the Mac menu bar or beside the Windows clock to open it again.

To hear the computer in the browser, turn on **Share sound** in the host's settings before connecting, then select **Sound** in the viewer. [The sound guide](docs/audio.md) covers permissions and muting.

To build apps for a particular server, set `OPENDESK_DEFAULT_SERVER` to its HTTPS origin before running either desktop build below. The release workflow also accepts this as a repository variable. Existing pairings and explicit server choices take precedence. To offer downloads in the dashboard, set `VITE_OPENDESK_MAC_DOWNLOAD` and `VITE_OPENDESK_WINDOWS_DOWNLOAD` to the URLs of the installers you host before building the dashboard. Omit them to hide the buttons. A server can also set them [when it starts](docs/self-hosting.md#your-own-name-logo-and-links), without a build, and that takes precedence. These are public build settings. Keep credentials out of them.

#### Mac

Building it needs macOS 13 or later, the Go version in [`host/go.mod`](host/go.mod) and the Xcode command line tools.

```sh
bash host/packaging/macos/build-app.sh build
```

That writes `build/OpenDesk.app`. macOS asks you to allow Screen Recording and Accessibility before it can show the screen or take input.

Turn on **Virtual monitor** in its settings to share a separate screen that fits the device you connect from. It relies on an undocumented part of macOS, so an update could break it, and the app then shares your main screen instead.

The app is unsigned, so macOS treats every new build as a different app. After an update you may need to sign in on the Mac again and click **Turn On…** for both permissions again. To avoid that on a Mac you build for yourself, sign with your own certificate by setting `OPENDESK_SIGNING_IDENTITY` to its SHA-1 from `security find-identity -v -p codesigning`.

#### Windows

The installer builds on a Mac, on Linux or in Git Bash on Windows. It needs Go and [NSIS](https://nsis.sourceforge.io), which is `makensis` in Homebrew and `nsis` in apt.

```sh
bash host/packaging/windows/build-installer.sh build
```

That writes `build/OpenDesk-0.1.0-setup.exe` for 64-bit Windows 10 and 11, on Intel, AMD and ARM. It isn't signed, so Windows says it protected your PC. Choose **More info**, then **Run anyway**. If Windows also asks about network access, either answer works.

OpenDesk installs for your account only and runs without administrator rights. It can't show or control the lock screen, elevation prompts, or programs that run as administrator.

**Match resolution** in Settings lets a controlling viewer temporarily change the primary display to a supported mode close to its window size. OpenDesk restores the previous mode 15 seconds after the last controlling viewer leaves, or immediately on quit. Leave this off to preserve the local resolution. It uses existing display modes and does not install a virtual display driver. For a single command-line run use `--match-display`.

#### Linux

See [the X11 setup guide](docs/linux.md) for the required FFmpeg and input tools, testing and limitations. Run `bash host/packaging/linux/build-archive.sh build` to make amd64 and arm64 archives.

### Using the browser viewer

The artwork on **Machines** reflects the type of computer reported by the host. Hover over the picture or open **Details** to read the type. Older hosts and some virtual machines show a generic computer. Updating the host refreshes the picture when it reconnects.

If you reinstall the host or sign in again after unpairing, select the offline entry and choose **Replace** when approving the computer. The old entry stays until the new host connects. Choose **Keep both** for different computers that share a name. If you renamed the old computer, expand **Reinstalled this computer?** to find it.

- **Ctrl+Alt+Shift+M** moves keyboard focus from the remote desktop to the session controls.
- **Quality → Auto** adjusts the bitrate, frame rate and resolution limits during a session. Manual choices remain available. **Fit** keeps the full desktop visible. **Fill** crops the edges without stretching the picture.
- **Stats** shows the network path, round trip, encode and decode time, current loss and frame delivery. See [performance checks](docs/streaming.md) for the limits and benchmarks.
- **Controller** maps a gamepad to keyboard and mouse input. Windows can also present a virtual controller if a compatible driver is already installed. [Controller setup](docs/gamepad.md) explains the restrictions. **Consoles** offers a local controller test and shortcuts for official Remote Play clients. OpenDesk only pairs computers.

### Hosted on Cloudflare

The Worker serves the dashboard, the API and signaling, with D1 for storage and a Durable Object for each computer. You need a Cloudflare account and a TURN key from its dashboard.

```sh
cd server/worker
bun run wrangler login
bun run wrangler d1 create opendesk
```

In [`wrangler.jsonc`](server/worker/wrangler.jsonc), add the printed `database_id` to the D1 binding and set `PUBLIC_ORIGIN` to the address the Worker will have. Then build the dashboard, set the secrets and deploy:

```sh
bun run --filter @opendesk/dashboard build
bun run wrangler secret put AUTH_SECRET
bun run wrangler secret put TURN_KEY_ID
bun run wrangler secret put TURN_KEY_API_TOKEN
bun run deploy
```

`AUTH_SECRET` is any random string of 32 characters or more.

Create your account as soon as the deploy finishes. The first account is yours and sign-up closes behind it. If it's already closed on your first visit, someone got there before you, so clear the accounts and register straight away:

```sh
bun run wrangler d1 execute opendesk --remote --command "DELETE FROM user"
```

If you lose your password, `bun run reset-password` prints a link where you choose a new one.

To have people confirm their address and reset their own password, turn on [Email Sending](https://developers.cloudflare.com/email-service/) for a domain in your account and set `EMAIL_FROM` to an address on it, such as `desk@example.com`. Sending to anyone but yourself needs the Workers Paid plan. Accounts made before that confirm their address the next time they sign in.

The landing page in [`client/site`](client/site) can share the domain. Deploy it as its own Worker and add it to the dashboard's `wrangler.jsonc` as a service binding named `SITE`. It then answers at `/`, and the dashboard stays at `/machines`.

To let more people in later, set `SIGNUP` in `wrangler.jsonc` to `open` and deploy again. It takes `first`, which is the default, `open` or `closed`.

### Self-hosted

One Docker Compose file runs the server behind Caddy, with coturn as an optional relay of your own. You need a Linux server and a domain.

```sh
cd deploy
./setup.sh
```

Set `DOMAIN` in the new `.env`, then start it:

```sh
docker compose up -d --build
```

Create your account straight away, because the first account is yours and sign-up closes behind it. [The self-hosting guide](docs/self-hosting.md) covers ports, your own name and logo, routes, coturn, adding people and what to do if sign-up is already closed.

### Customize your server or viewer

[Change the dashboard name, logo, colors and installer links](docs/self-hosting.md#your-own-name-logo-and-links) without rebuilding it. For custom routes, email delivery or a replacement dashboard, see the [Bun server example](docs/custom-server.md). You can also [build a viewer with the account SDK](docs/embedding.md#your-own-interface-for-an-opendesk-server) and keep the same sign-in and computer list.

### Embedded in your app

Your app keeps its own login and subscription check. Your backend pairs computers with a project key and signs a short-lived grant for each session, and the page renders `<RemoteDesktop>` from `@opendesk/react`. It needs one of the two servers above.

```sh
cd examples/embed
cp .env.example .env
```

Set `OPENDESK_URL` in `.env` to your server's address and run `bun run key`. Add the key it prints to `.env`, register the proof it prints in your server's dashboard within five minutes, then start the example with `bun run start`. [The embedding guide](docs/embedding.md) walks through it, including the single endpoint to add to an existing backend.

### On your iPhone or iPad

The dashboard works in any phone's browser. The app adds a full screen without browser bars, and support for hardware keyboards and trackpads. It needs iOS 26, a Mac with Xcode 26 or later, and one of the two servers above.

Create `client/ios/Config/Local.xcconfig`, which Git ignores:

```
DEVELOPMENT_TEAM = ABCDE12345
OPENDESK_BUNDLE_ID = com.example.opendesk
OPENDESK_SERVER = https:/$()/desk.example.com
```

The team ID is on your [Apple developer account page](https://developer.apple.com/account), and the bundle ID can be anything nobody else uses. The server line is optional and saves typing the address in the app. It needs the odd `/$()/`, because these files treat `//` as a comment.

Open `client/ios/OpenDesk.xcodeproj` in Xcode, choose your iPhone and press Run. A free Apple account works, but its apps stop opening after seven days and need another Run.

## Repository layout

| Folder                                 | Contents                                               |
| -------------------------------------- | ------------------------------------------------------ |
| [`host/`](host)                        | The Go app on the computer being controlled            |
| [`client/sdk`](client/sdk)             | `@opendesk/client`, the viewer in plain TypeScript     |
| [`client/react`](client/react)         | `@opendesk/react`                                      |
| [`client/dashboard`](client/dashboard) | The web app for signing in and connecting              |
| [`client/ios`](client/ios)             | The iPhone and iPad app, in Swift                      |
| [`client/site`](client/site)           | The project's website                                  |
| [`client/ui`](client/ui)               | Components and styles the dashboard and website share  |
| [`server/core`](server/core)           | API, accounts and signaling, shared by both servers    |
| [`server/worker`](server/worker)       | The Cloudflare Worker                                  |
| [`server/selfhost`](server/selfhost)   | The Bun server                                         |
| [`shared/`](shared)                    | Protocol schemas, signing code and cross-language data |
| [`deploy/`](deploy)                    | Docker Compose, Caddy and coturn                       |
| [`examples/embed`](examples/embed)     | A small site with its own login that embeds OpenDesk   |
| [`examples/viewer`](examples/viewer)   | A custom interface for people with an OpenDesk account |
| [`tests/e2e`](tests/e2e)               | Tests that stream from a host to a real browser        |
| [`brand/`](brand)                      | Logo and icons                                         |

## Checks

```sh
bun run check
```

This runs formatting, lint, the no-comments rule, type checks, TypeScript and Go tests, and the dashboard build. On a Mac with Xcode 26 it also tests and builds the iPhone app. The browser tests are separate and need Google Chrome:

```sh
bun run --filter @opendesk/client test:browser
bun run e2e
```

[CONTRIBUTING.md](CONTRIBUTING.md) has the setup details.

## Documentation

- [Architecture](docs/architecture.md): how the pieces fit, the trust model and its limits
- [Protocol](docs/protocol.md)
- [Embedding](docs/embedding.md)
- [Game controllers](docs/gamepad.md)
- [Self-hosting](docs/self-hosting.md)
- [Security policy](SECURITY.md)

## License

[Apache-2.0](LICENSE). The bundled Geist fonts are under the [SIL Open Font License](client/ui/src/fonts/LICENSE.txt), and the iPhone app uses [WebRTC](https://webrtc.org/support/license) through [prebuilt binaries](https://github.com/stasel/WebRTC).
