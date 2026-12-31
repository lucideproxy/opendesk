# Set up OpenDesk

## Quick start

[Download the desktop preview](https://opendesk.rip/download) on the computer you want to control. Windows may warn about the unsigned installer. The Mac app has no Developer ID or notarization and macOS may block it. Copy the app to Applications before opening it. Linux users can follow the [X11 guide](linux.md).

On Mac and Windows the server field suggests `https://opendesk.rip` by default. You can create an account there and verify your email. For a self-hosted account, replace it with your own dashboard address before choosing **Connect**. You can use the same download with either server. An upgrade preserves your server. To switch later, choose **Unpair** in Settings, then **Change Server**.

The preview offers manual update checks in Settings. Automatic checks are off by default. If you enable them, the host checks `https://opendesk.rip/updates.json` at launch and every six hours. On Windows it installs new packages from GitHub after a minute without viewers. On Mac, choose **Install Update** when you are at the computer. You may need to sign in again and grant Screen Recording and Accessibility. It verifies the signed file list and package digest before installation. These updates are separate from your server. Linux updates are manual.

### Build from source

To build OpenDesk from source you need the repository, [Bun](https://bun.sh) 1.4.4, and a computer running the host app.

```sh
git clone https://github.com/lucideproxy/opendesk
cd opendesk
bun install
```

## The host app

1. Set up [your own server](self-hosting.md) or [the Cloudflare Worker](#hosted-on-cloudflare). When upgrading, deploy the matching API and dashboard together before installing the new host. Reload any open dashboard tabs. Computers already on the account stay registered.
2. Install the host on the computer you want to control. Enter your dashboard address, choose **Connect**, then **Sign In**. Sign in or create an account in the browser. Check the computer name and account email, then choose **Add computer**. Only approve sign-ins you started yourself.
3. On your other device, open the same dashboard, sign in to the same account and select the computer to connect. The host keeps running when you close its window. Look in the Mac menu bar or beside the Windows clock to open it again.

To hear the computer in the browser, turn on **Share sound** in the host's settings before connecting, then select **Sound** in the viewer. [The sound guide](audio.md) covers permissions and muting.

To build apps for a particular server, set `OPENDESK_DEFAULT_SERVER` to its HTTPS origin before running either desktop build below. The release workflow also accepts this as a repository variable. Existing pairings and explicit server choices take precedence. To offer downloads in the dashboard, set `VITE_OPENDESK_MAC_DOWNLOAD` and `VITE_OPENDESK_WINDOWS_DOWNLOAD` to the URLs of the installers you host before building the dashboard. Omit them to hide the buttons. A server can also set them [when it starts](self-hosting.md#your-own-name-logo-and-links), without a build, and that takes precedence. These are public build settings. Keep credentials out of them.

### Mac

Building it needs macOS 13 or later, the Go version in [`host/go.mod`](../host/go.mod) and the Xcode command line tools.

```sh
bash host/packaging/macos/build-app.sh build
```

That writes `build/OpenDesk.app`. macOS asks you to allow Screen Recording and Accessibility before it can show the screen or take input.

Turn on **Virtual monitor** in its settings to share a separate screen that fits the device you connect from. It relies on an undocumented part of macOS, so an update could break it, and the app then shares your main screen instead.

The app is unsigned, so macOS treats every new build as a different app. After an update you may need to sign in on the Mac again and click **Turn On…** for both permissions again. To avoid that on a Mac you build for yourself, sign with your own certificate by setting `OPENDESK_SIGNING_IDENTITY` to its SHA-1 from `security find-identity -v -p codesigning`.

### Windows

The installer builds on a Mac, on Linux or in Git Bash on Windows. It needs Go and [NSIS](https://nsis.sourceforge.io), which is `makensis` in Homebrew and `nsis` in apt.

```sh
bash host/packaging/windows/build-installer.sh build
```

That writes `build/OpenDesk-0.1.0-setup.exe` for 64-bit Windows 10 and 11, on Intel, AMD and ARM. The installer is unsigned. Verify its source before you run it.

OpenDesk installs for your account only and runs without administrator rights. It can't show or control the lock screen, elevation prompts, or programs that run as administrator.

**Match resolution** is on by default. It lets OpenDesk adjust the primary display's resolution and, on supported Windows PCs, the size of text and apps to fit the viewer's window. Preview 0.1.1 only adjusts resolution. OpenDesk restores the original settings 15 seconds after the last controlling viewer leaves, or immediately on quit. Turn it off in Settings to keep the local display settings unchanged. It uses existing display modes and does not install a virtual display driver. A host you run from the command line leaves the display alone unless you turned the setting on. For a single run use `--match-display`.

### Linux

See [the X11 setup guide](linux.md) for the required FFmpeg and input tools, testing and limitations. Run `bash host/packaging/linux/build-archive.sh build` to make amd64 and arm64 archives.

### Using the browser viewer

The artwork on **Machines** reflects the type of computer reported by the host. Hover over the picture or open **Details** to read the type. Older hosts and some virtual machines show a generic computer. Updating the host refreshes the picture when it reconnects.

If you reinstall the host or sign in again after unpairing, select the offline entry and choose **Replace** when approving the computer. The old entry stays until the new host connects. Choose **Keep both** for different computers that share a name. If you renamed the old computer, expand **Reinstalled this computer?** to find it.

- **Ctrl+Alt+Shift+M** moves keyboard focus from the remote desktop to the session controls.
- **On a phone or tablet**, tap to click, swipe to scroll, hold for a right-click, hold and move to drag, and pinch to zoom.
- **Quality → Auto** adjusts the bitrate, frame rate and resolution limits during a session. Manual choices remain available. **Fit** keeps the full desktop visible. **Fill** crops the edges without stretching the picture.
- **Stats** shows the network path, round trip, encode and decode time, current loss and frame delivery. See [performance checks](streaming.md) for the limits and benchmarks.
- **Controller** maps a gamepad to keyboard and mouse input. Windows can also present a virtual controller if a compatible driver is already installed. [Controller setup](gamepad.md) explains the restrictions. **Consoles** offers a local controller test and shortcuts for official Remote Play clients. OpenDesk only pairs computers.

## Hosted on Cloudflare

The Worker serves the dashboard, the API and signaling, with D1 for storage and a Durable Object for each computer. You need a Cloudflare account and a TURN key from its dashboard.

```sh
cd server/worker
bun run wrangler login
bun run wrangler d1 create opendesk
```

In [`wrangler.jsonc`](../server/worker/wrangler.jsonc), add the printed `database_id` to the D1 binding and set `PUBLIC_ORIGIN` to the address the Worker will have. Then build the dashboard, set the secrets and deploy:

```sh
bun run --filter @opendesk/dashboard build
bun run wrangler secret put AUTH_SECRET
bun run wrangler secret put TURN_KEY_ID
bun run wrangler secret put TURN_KEY_API_TOKEN
bun run deploy
```

`AUTH_SECRET` is any random string of 32 characters or more.

Keep the new deployment private while you create the first account. With the default `SIGNUP=first`, registration closes after that. If a new deployment already has an account you don't recognize, restrict access and investigate before connecting any computers.

If you lose your password, `bun run reset-password` prints a link where you choose a new one.

To have people confirm their address and reset their own password, turn on [Email Sending](https://developers.cloudflare.com/email-service/) for a domain in your account and set `EMAIL_FROM` to an address on it, such as `desk@example.com`. Sending to anyone but yourself needs the Workers Paid plan. Accounts made before that confirm their address the next time they sign in.

To let more people in later, set `SIGNUP` in `wrangler.jsonc` to `open` and deploy again. It takes `first`, which is the default, `open` or `closed`.

### Optional Turnstile on a public Worker

Self-hosted servers skip this check by default. For a public Worker, create a managed [Turnstile widget](https://developers.cloudflare.com/turnstile/) for the HTTPS hostname of `PUBLIC_ORIGIN`. Set `TURNSTILE_SITE_KEY` under `vars` in the deployed `wrangler.jsonc` and store `TURNSTILE_SECRET` as a Worker secret. Keep both together. With only one value configured, password sign-in and sign-up are blocked.

The dashboard requests a fresh token for each attempt. The Worker checks the hostname and the `login` or `signup` action with Cloudflare before processing the password. Users visiting `PREVIOUS_ORIGIN` are directed to the current domain to sign in. Test sign-in before setting `SIGNUP=open`. Keep email verification and [relay budgets](self-hosting.md#relay-budgets) enabled on public servers.

### Move a Worker to another domain

Keep both domains on the same Worker and use the existing database and Durable Objects. Set `PUBLIC_ORIGIN` to the new HTTPS origin and `PREVIOUS_ORIGIN` to the old HTTPS origin without a trailing slash. Only use an address you still control. Hosts sign requests for their configured server, so they need the old address to keep working. Each domain checks its own request origin and users sign in again on the new domain.

Use the new address for installers and the site. Remove the previous binding and route after hosts and clients have moved, before giving up control of that domain.

### Serve the site and docs on your domain

The [public site](../client/site) can share the dashboard's domain. From the repository root, build it with the public hostname. Replace `desk.example.com` so the Markdown links and prompts point to your own site.

```sh
OPENDESK_SITE_DOMAIN=desk.example.com bun run --filter @opendesk/site build
```

Deploy [the site Worker](../client/site/wrangler.jsonc) with its built assets. In the dashboard Worker's [configuration](../server/worker/wrangler.jsonc), add the following service binding to the top-level object. If you renamed the site Worker, use its new name for `service`.

```json
{ "services": [{ "binding": "SITE", "service": "opendesk-site" }] }
```

Redeploy the dashboard Worker. Check that `/docs/` opens the guides, `/docs/agents.md` returns Markdown, `/llms.txt` lists your domain and `/machines` still opens the dashboard. For a separate static site, serve the contents of `client/site/dist` from the domain root with extensionless HTML routes. Set `OPENDESK_DASHBOARD_URL` to the full HTTPS address of the dashboard during the site build.
