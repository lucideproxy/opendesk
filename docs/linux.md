# Linux host

OpenDesk can share a running X11 desktop from the command line. Start it as the user who owns the desktop, in a terminal inside that session. No administrator privileges, kernel input devices or changes to X server access control are needed.

The viewer sees **the entire X11 root screen**, including all monitors in an extended desktop. Only local displays such as `:0` and `:1.0` with one root screen are supported. Wayland and Xwayland are unsupported. Choose an X11 login session to share a screen. Pairing and status also work without a display.

## Install

Install FFmpeg with the `x11grab` input, `libx264` encoder and `tee`, `framecrc`, `h264` and `rawvideo` muxers. Control needs XTEST, the standard Linux evdev key layout and `xdotool` for typing text. XFIXES supplies cursor images. On Debian or Ubuntu, install the runtime packages with `apt install ffmpeg xdotool`.

Download the [Linux preview](https://opendesk.rip/download#linux) for your processor, extract it and open a terminal in the extracted directory. To update, stop the host and replace the binary. The packaged host uses `https://opendesk.rip` on first run unless you pass `--server`. Saved registrations keep their original address.

Alternatively, build it from the repository root with the Go version specified in `host/go.mod`.

```sh
cd host
CGO_ENABLED=0 go build -o opendesk-host ./cmd/opendesk-host
```

To package both amd64 and arm64, run `bash host/packaging/linux/build-archive.sh build` from the repository root on Linux or macOS. Set `OPENDESK_RELEASE` to label a build. Each archive contains the host, license and this guide. Extract the archive matching your CPU and run the commands below in its directory. Install the runtime dependencies separately.

## Sign in and run

Replace the example address with your dashboard's HTTPS origin. Start with view-only access.

```sh
./opendesk-host run --headless --server https://desk.example.com --input none
```

Keep the host running. On first setup open the latest `OPENDESK_SIGN_IN_URL` privately in a browser. Sign in, check the account and computer name and choose **Add computer**. The link expires after five minutes. Keep terminal output out of logs and support tickets.

To allow keyboard and mouse input for viewers with control access, stop the host with Ctrl+C and run `./opendesk-host run --headless --input native`. Check it with `./opendesk-host status`. Stop the host before running `./opendesk-host reset` to forget the account locally.

`--headless` selects terminal output. Screen capture still needs the session's `DISPLAY` and its X authority file. Keep the session's environment, including `XAUTHORITY` if set. The host checks the display and starts capture when a viewer connects. A ready status alone only confirms the signaling connection. Avoid running as root, disabling X authentication, or forwarding the display over TCP.

## Storage and limitations

- Pairing secrets are stored unencrypted under `$XDG_CONFIG_HOME/OpenDesk/Secrets` or `~/.config/OpenDesk/Secrets`. OpenDesk requires its own directories to be private (0700) and records to be private files (0600). It rejects links and unsafe existing permissions. Protect the account and its backups. Other processes running as that user can read or replace these secrets and interact with the X11 desktop.
- `--config-dir` selects a separate identity by the absolute settings path. Its secret stays in the same per-user store. Use the same setting for pairing, running, inspecting and resetting that identity.
- The host encodes H.264 on the CPU. High resolutions and frame rates need more CPU and memory bandwidth. The host resets the X screensaver during capture. Desktop lock and power policies can still apply.
- There is no Linux tray, automatic start at login, virtual monitor or Wayland portal integration. This command-line host does not set up a desktop or a display server.

## Test without sharing a desktop

Run `./opendesk-host run --headless --source pattern --input none` after pairing to send a moving test pattern. Test patterns ignore remote input by default. Use `--input log` to inspect test events without controlling the desktop.

With `xvfb` and the runtime dependencies installed, run the following from `host/`.

```sh
CGO_ENABLED=0 go test -count=1 -v ./internal/platform ./internal/media/linux ./internal/keystore/linux
```

The desktop tests start their own authenticated Xvfb server with TCP disabled. They use only that virtual screen and its input devices. They skip when Xvfb or a required helper is missing.
