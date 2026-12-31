# Host platform contract

Each operating system implements the interfaces in `host/internal/media`, `host/internal/input`, `host/internal/keystore` and `host/internal/tray`.

## Video source

- The context passed to `Start` covers the whole stream. Cancelling it stops capture, and `Close` still has to be called.
- `Start` returns an error when capture can't begin, for example `media.ErrPermission`.
- A screen source wakes a sleeping display when it starts and keeps it awake until it stops, because a sleeping display can't be captured. The test pattern never touches the display.
- A source recovers from temporary problems by itself, such as a display changing resolution.
- `Failed` receives one error when a running source stops for good. It stays silent after a normal `Close` or cancellation. The session then ends capture and tells the viewer.
- `deliver` is never called after `Close` returns, and must not call `Close` itself, which would deadlock.

- `Config.HideCursor` leaves the cursor out of the picture.

## Cursor

- `Watch` runs until its context is cancelled and then returns nil. It returns `cursor.ErrUnavailable` when the system can't report the cursor, either at the start or later. The session then captures the cursor in the video again.
- `changed` is called from one goroutine, first with the current state and then on every change.
- `Shape` keeps the same pointer while the cursor looks the same. It's nil when the cursor is hidden or on another display.
- `X` and `Y` use the same 0 to 1 range as `MoveTo`.
- `DisplayWidth` is the shared display's width in points, and is set even when `Shape` is nil.
- A Windows app can delete its cursor while it's still showing. The host then sends the standard arrow, so the viewer never loses the pointer.

## Input

- `MoveTo` takes 0 to 1 across the shared display, with the origin at the top left.
- When the pointer is on another display, relative movement, clicks and scrolling start from the middle of the shared one, so nothing lands where the viewer can't see it.
- `MoveBy` takes whole display points on a Mac. On Windows it takes mouse counts, so the pointer speed in the Windows settings applies as it does to a real mouse.
- `Wheel` takes DOM pixels. Positive `dy` scrolls down and positive `dx` scrolls right.
- `Close` releases every held key and button.

## Virtual controller

- `Gamepad` plugs in one controller of the asked layout and returns once Windows can use it. It returns `gamepad.ErrDriverMissing` when no driver is installed and `errors.ErrUnsupported` on a platform that can't do it, such as a Mac. The host never installs a driver.
- On Windows it talks to an installed [ViGEmBus](https://github.com/nefarius/ViGEmBus) driver directly, without its client library.
- `Update` takes the whole state. After an error the session tries the current state again every 4 ms, and gives up and unplugs after a second of errors.
- `Close` unplugs the controller. The driver also unplugs it when the host's process ends, so a crash leaves nothing behind.
- The session opens a controller only for a viewer that may control the computer and asked for one, and it puts the controller back to neutral after 500 ms without a packet.

## Matching the viewer

`DisplayFitter` lets a controlling viewer request a display size. Platforms that return `errors.ErrUnsupported` omit the setting. Size changes settle for 200 ms and are applied at most every two seconds.

On Windows, **Match resolution** uses the primary display. The host converts the viewer size to physical pixels, prefers a similar aspect ratio and a standard 16:9 or 16:10 size, and checks that Windows accepts the mode. It keeps orientation and color depth, and prefers the current refresh rate but accepts another one from 60 Hz up.

The host uses the starting Windows scale to choose a resolution, then matches the scale to the confirmed resolution and the viewer's window. It tracks the scale step relative to the Windows recommendation so it can restore the setting even if the recommendation changes with the resolution. It skips scaling when it cannot identify a single active display or verify the reported percentage against its effective DPI. Windows exposes the scale steps through undocumented display configuration requests. If they fail, resolution matching still works.

`Fitter.OnByDefault` turns the setting on in the packaged app until the user chooses. `host.json` records an explicit choice as `virtualMonitor` or `virtualMonitorOff`. A view-only session cannot trigger a change. After a manual change OpenDesk leaves the selection alone. The recovery file `display.json` records the original, confirmed and pending resolutions and scales in the host configuration directory. If the app exits unexpectedly, restart OpenDesk to retry restoration.

### Mac virtual monitor

- Capture, the cursor and input have to agree on which display is shared, so on a Mac all three ask the same `Shared` value.
- The monitor exists while someone watches and for 15 seconds after, so a reconnect finds its windows where they were. Turning the setting off or quitting removes it at once.
- It refreshes 120 times a second, or 60 on a Mac that refuses that, so a viewer can choose 120 fps.
- Its shorter side has at least 800 points and its longer side at most 2560. It changes size at most every 2 seconds, and the last size wins.
- When it can't be created, or capture can't start on it, the host shows a problem and shares the main display.
- `Config.MaxSize` turns with the display, so a portrait screen gets the longer limit for its height.

## Start at login

- `Autostart` returns `errors.ErrUnsupported` when the host can't register itself, for example when it runs outside an app bundle. The settings window then leaves the option out.
- On Windows it's an entry in the account's `Run` key. Turning OpenDesk off in Task Manager or the Windows settings counts as off here too.
- The host turns it on once, right after its first successful pairing, because people pair a machine to reach it later. After that only the settings window changes it. Uninstalling on Windows removes the entry, and when the settings are kept, installing again puts it back.

## Command line

- The app takes no commands or options besides `--help` and `--version`. Otherwise any program running as the user could start it with its own server and no window, and borrow its screen and input permissions.
- The host treats itself as the app when its real path is inside an `.app` bundle, or when its own code signature is the app's. A copy or a link of the app's binary is refused in the same way.
- A binary from `go build ./cmd/opendesk-host` has neither, so it keeps the commands for tests and development.
- On a Mac, settings and logs live in the home folder from the account record, and `HOME` has no effect on them.
- On Windows the installer's build is marked as the app when it's built, and takes no commands either. Windows starts it with `--at-login` when the account signs in. A second start brings the running app's window forward and exits.
- The app has no terminal, so on Windows a crash is written to `crash.log` next to `host.log`, and a failed start shows a message box.

## Key storage

- `keystore.ErrNotFound` means the secret was never saved. A locked or unreachable store must return a different error, because the host creates a new identity when it sees `ErrNotFound` and would lose its pairing. The host shows the problem and tries again every 10 seconds.
- `keystore.ErrUnreadable` means the secret is there but this app can never open it. macOS ties a secret to the build that saved it when the app has no Developer ID, so a rebuilt app can delete the old pairing but never read it. The host then sets `CanStartOver`, and `StartOver` erases that pairing only if it still can't be read.
- On Windows a secret is a file in `%LOCALAPPDATA%\OpenDesk\Secrets`, encrypted by Windows for this account. A file that Windows can't decrypt counts as `keystore.ErrUnreadable`, for example after an administrator reset the account's password.
- A removal that can't be saved still ends that access at once. The host keeps the problem visible and tries to save it again until it works.
- Everything that decides who gets in lives in the key store and never in a plain file: the host key, whether an account paired it, trusted issuers, the time of the last removal, and the server address. Otherwise any program running as the user could add its own key and borrow the host's screen and input permissions.

## Who gets in

- A computer paired from a signed-in browser belongs to that account. Any browser signed in to the account gets in without another code: the server adds `browser` to its `session.request`, and the host checks that `browser` names the grant's issuer, checks the signature, saves the key and shows a notice. The key is trusted only once it's saved.
- Without `browser`, an unknown key is refused. A computer paired by a project trusts only that project's key, even when the server sends `browser`.
- The host remembers when a browser was last removed in the app, also across restarts. After that, a browser that isn't on the list has to have signed in later than the removal, whatever its key is.
- When the server revokes a key, or leaves it out of `server.ready`, the host drops it without remembering, because the server stops vouching for it.
- A computer that belongs to an account stays paired when nobody is on its list. One paired by a project starts over when it loses that key.
- Pairings saved by versions that had a recovery code belong to an account, so they don't need pairing again.

## Window and menu

- The main window shows what matters now: the status, a **Sign In** button, a new browser to review or a permission that needs attention. Everything else is in the settings window. The menu bar item, or the icon in the notification area on Windows, only has the status, Disconnect, and ways to open the two windows.
- Opening the app shows the main window. Started at login, it stays closed unless the computer still has to be set up. Closing the window leaves the host running, and the Dock icon, the menu or a second start on Windows brings it back.
- Quitting calls `Stop`, which ends the session and waits up to three seconds for the host to finish. On Windows, `WM_CLOSE` sent to the hidden window of class `OpenDesk.Host` quits the app in the same way, which is how the installer closes it before an update.

- `Access` lists every key the host trusts. Another browser signed in to the account joins the list when it first connects. Removing an entry works while the server is unreachable.
- `Notice` reports a browser that got in by pairing or by signing in until someone dismisses it. It can't be dismissed while a viewer is connected, because the notice may be about that viewer.
- **Sign In** opens the system browser at the configured server's `/add` page. The user confirms the computer and account before the host accepts access. A headless host prints the single-use `OPENDESK_SIGN_IN_URL`. Keep this link private. For [project integrations](embedding.md#pair-a-computer), use **Pair with another app** on Mac and Windows, or the CLI `pair` command.
- `Unpair` forgets the local association and returns to **Sign In**. The settings window offers it only while the computer is paired and nobody is connected.
- After an `Unpair`, a computer that belongs to an account also asks the server once to delete its old entry, in the background and for at most five seconds. The local part never waits for that. If the server can't be reached or refuses, the log says so and the entry stays in the dashboard until someone removes or replaces it. Quitting lets a request that already started finish.
- The request is `POST /api/host/retire` without a body. Its bearer is a host token that lasts a minute and is signed with the old host key. Its `aud` is the full address of that endpoint, so a signaling or pairing token can't delete anything and this one can't connect. The server deletes the entry only when both the machine ID and the host key match. Every pairing has a new ID and key, so a late request can't touch a newer entry.
- Nothing else deletes the entry: not quitting, resetting or uninstalling, a lost connection, a browser signing out, a removal in the dashboard, or removing access in the app. A computer paired by a project never asks, and the server would refuse it.
- `NeedsServer` makes the main window ask for the server address, because an app started from Finder has no command line. `SetServer` checks the address and returns an error the window shows, without waiting for the network. An address without a scheme gets `https://`, and plain `http` works only for this computer itself.
- `CanChangeServer` is true only while the computer isn't paired. A paired host never moves to another server.
- The window and the menu read the system permissions themselves, so `Problem` leaves them out.
