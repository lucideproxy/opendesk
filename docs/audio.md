# Sound

The host can send what the computer plays to the viewer. It's off until someone turns it on at the computer, and even then nothing is captured until a viewer switches it on. It never records a microphone.

## Turning it on

Sound works on macOS 13 or later and on Windows 10 and 11. In the installed app, open **Settings** and turn on **Share sound**. It's off until then, and the app remembers the choice. On a Mac it uses the Screen Recording permission, which the main window asks for when it's missing.

Changing the setting drops the current connection, because an offer either has sound or it doesn't. The viewer reconnects by itself a moment later.

Turning it off stops the capture and the sending first and saves the setting afterwards, so a slow or failing disk can't keep the sound on. When the setting can't be saved, **Settings** says so below the switch until **Try Again** or another change is saved, because the old setting would return with the next start. When it can't be read at the start, sound stays off.

While someone is connected, **Share sound** can be turned off but not on, because the click could come from the viewer's mouse. Disconnect them first. This applies to every viewer, including those who may only watch. It guards the switch and nothing else: someone who controls the computer can run programs on it, so they could still change the settings file or leave something behind that clicks the switch after they left. Only give control to people you trust with the whole computer.

While a viewer listens and the sound can't be captured, for example without a playback device, the window shows the reason and the video carries on.

### On the command line

The command line host ignores the saved setting, has no switch for it in its window, and shares sound only with a flag.

```sh
cd host
go build -o opendesk-host ./cmd/opendesk-host
./opendesk-host run --server https://desk.example.com --sound system
```

| `--sound` | What a viewer can listen to                                        |
| --------- | ------------------------------------------------------------------ |
| `off`     | Nothing. The default, and the connection offers no audio           |
| `system`  | Everything the computer plays                                      |
| `tone`    | A made up tone, 440 Hz left and 660 Hz right, for tests and set-up |

A **Sound** button then appears in the dashboard's session controls. The dashboard tries to play sound as soon as the host offers it. Muting remembers your choice on this browser for that computer. If the browser blocks automatic playback, select **Sound** to start listening. Anyone who may watch the screen may listen, including people who can't control the computer.

With `--sound system` on a system that can't do it, the host refuses to start instead of staying silent.

## In your own app

`<RemoteDesktop>` reports `{ available, muted }` through `onSoundChange`, and its ref has `setMuted(muted)`. Without React, the session has `sound`, `setMuted(muted)` and a `sound` event.

```tsx
<RemoteDesktop ref={desktop} onSoundChange={setSound} {...options} />
<button hidden={!sound.available} onClick={() => desktop.current?.setMuted(!sound.muted)}>
  {sound.muted ? "Turn sound on" : "Mute"}
</button>
```

Call `setMuted(false)` from a click, because browsers don't let a page play sound by itself. When the browser refuses, the session goes back to muted and reports the `sound-blocked` warning. The sound plays in an element of its own, so leave the video element muted.

## How it works

| Step     | macOS                                                             | Windows                                                        |
| -------- | ----------------------------------------------------------------- | -------------------------------------------------------------- |
| Capture  | ScreenCaptureKit, in a stream of its own that only asks for sound | WASAPI loopback on the default playback device, in shared mode |
| Consent  | The Screen Recording permission that the picture already needs    | None, because Windows doesn't ask for playback                 |
| Left out | OpenDesk's own sound, and the microphone                          | The microphone, because only playback devices are ever opened  |
| Changes  | The sound comes from the apps, whichever device plays it          | The host looks for a new default device every second           |

Both deliver 48 kHz stereo to the same packer in `host/internal/audio`. It cuts the sound into 20 ms pieces, encodes them with the Opus encoder of [pion/opus](https://github.com/pion/opus), which is plain Go under the MIT licence, and stops sending after 200 ms of silence. The [protocol](protocol.md#sound) has the details of the track and the `sound` message.

When a device is unplugged or refuses to open, the video carries on and the host tries again every two seconds for as long as the viewer wants sound. When someone stops the sharing from the macOS menu bar, the whole session ends and the viewer doesn't reconnect by itself.

## Writing a source

A source implements `audio.Source`, which has one method.

- `Capture` blocks until its context is cancelled and then returns nil. It releases everything before it returns, and can be called again.
- `deliver` gets interleaved stereo at 48 kHz with the time at which the block ended. It's never called after `Capture` returned.
- It returns an error when it can't start or can't go on, and `audio.ErrStopped` when the person at the computer ended it, even if the context was cancelled at the same moment.
- Cancelling has to work while it's still starting and while sound is piling up. Nothing delivered after that is encoded or sent.
- Only opening playback devices is allowed. A source must never open a microphone.

## Limits

- Both captures are new, and nobody has listened to a real computer with them yet. The Mac one has only been tested with made up samples, and the Windows one has only been compiled.
- Protected playback, such as some streaming services, can be silent.
- Exclusive mode programs on Windows take the device for themselves, so their sound can't be captured.
- Sound and picture aren't synchronised on purpose, because waiting for each other would delay the picture.
