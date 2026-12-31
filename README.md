# OpenDesk

Control a Mac, Windows PC or Linux desktop from a browser, iPhone or iPad. OpenDesk streams video, audio and input over WebRTC. It connects directly when possible and can fall back to a TURN relay.

**Preview.** Build from source. Linux requires X11. The iOS app has only been tested in the simulator, and OpenDesk has not had an independent security audit.

## Quick start

1. Set up a server with [Docker Compose](docs/self-hosting.md) or [Cloudflare Workers](docs/setup.md#hosted-on-cloudflare). Create the first account before opening the server to others.
2. [Install the host](docs/setup.md#the-host-app) on the computer you want to control. Choose **Sign In** and approve the computer in your browser.
3. Open the dashboard on another device, sign in to the same account and choose **Connect**. Only approve computers you recognize.

[Viewer controls](docs/setup.md#using-the-browser-viewer) · [Sound](docs/audio.md) · [Game controllers](docs/gamepad.md) · [iPhone and iPad](docs/setup.md#on-your-iphone-or-ipad)

## Add OpenDesk to your app

[Documentation](docs/index.md) · [Integration quickstart](docs/integration-quickstart.md) · [Guide for coding agents](docs/agents.md)

Keep your own login and use the [React or TypeScript SDK](docs/embedding.md) to connect to computers registered with your project. The [working example](examples/embed) shows how your backend authorizes each session.

You can also [customize the dashboard](docs/self-hosting.md#your-own-name-logo-and-links), [extend the server](docs/custom-server.md) or [build a viewer for existing OpenDesk accounts](docs/embedding.md#your-own-interface-for-an-opendesk-server).

## Development

[Contributing](CONTRIBUTING.md) · [Architecture and trust](docs/architecture.md) · [Protocol](docs/protocol.md) · [Security](SECURITY.md)

## License

[Apache-2.0](LICENSE). The bundled Geist fonts are under the [SIL Open Font License](client/ui/src/fonts/LICENSE.txt), and the iPhone app uses [WebRTC](https://webrtc.org/support/license) through [prebuilt binaries](https://github.com/stasel/WebRTC).
