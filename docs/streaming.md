# Streaming quality and measurements

## Set the picture

New dashboard sessions start on **Auto**. The initial limits are 60 fps and 20 Mbps. Auto can lower them to 720p at 30 fps and 2 Mbps during sustained loss, buffering or overload. It waits for recovery before raising the limits. A still desktop can recover its detail without producing 60 different frames each second. The host's WebRTC congestion controller continues to choose the actual sending rate.

A fast browser display with spare capacity can try 120 fps at up to 50 Mbps. Auto avoids this step when the current picture is larger than 1920 × 1080 in area, because the host would lower its resolution. The monitor, host and browser all need to keep up. A 60 Hz monitor cannot produce 120 different desktop refreshes a second.

Editing any stream limit switches to **Manual**. Existing manual settings survive an upgrade. **Automatic** resolution lets the host reduce the picture under load, including when only the bitrate has been changed. **Native** requests the host's current size, subject to a maximum area of 3840 × 2160 and a maximum side of 4096 pixels. A fixed resolution can reduce the highest achievable frame rate.

When the host shrinks the picture to save bandwidth or encoding time, **Automatic** resolution moves it down to a standard size such as 2560 × 1440, 1920 × 1080 or 1680 × 1050. It keeps the shape of the desktop, so a desktop that isn't 16:9 or 16:10 gets a standard height and its own width: 2560 × 1661 becomes 1664 × 1080. A desktop that arrives at full size is left alone. The viewer tries a larger size again after 30 healthy seconds, and waits up to 10 minutes between attempts that fail. To get a full 16:9 or 16:10 picture from a Windows desktop with another shape, leave **Match resolution** on in the OpenDesk app on that computer, or choose the resolution in Windows.

**Fit** shows the whole picture. **Fill** crops the edges. Neither mode changes the host display. On a Mac, the optional virtual monitor provides a separate desktop. On Windows, **Match resolution** changes the primary display's resolution and, when available, its scale while someone controls the computer.

## Match resolution on Windows

The Windows app changes the primary display to suit the viewer, and restores it 15 seconds after the last controlling viewer leaves or as soon as you quit. This is on unless you turn off **Match resolution** in Settings, and OpenDesk remembers that choice. Turn it off when someone else is using the same screen. A host run from the command line only does this with `--match-display` or when the setting was turned on.

- **Size:** OpenDesk picks from the modes Windows lists for the display and prefers standard 16:9 and 16:10 sizes such as 1920 × 1080, 1920 × 1200 and 2560 × 1440. A 2560 × 1661 desktop at 100% scale becomes 1920 × 1080 for a maximized browser on a 1920 × 1080 screen. At 150% scale it becomes 2560 × 1440 if the display offers that. Another shape, such as 4:3, is used only when it fits the viewer much better.
- **Windows scale** controls the size of apps, menus and text. OpenDesk chooses a supported percentage based on the resolution Windows actually applied and the viewer's window size. For example, a 1920 × 1080 window can use 100% on a 1920 × 1080 desktop or 200% on a 3840 × 2160 desktop. Scaling can change even if the resolution stays the same. Preview 0.1.1 adjusts resolution only.
- **Small viewers:** A phone or a small window counts as at least 800 pixels tall before scaling, and turning a phone doesn't change the size.
- **Refresh rate:** The current rate is preferred. A lower one is accepted down to 60 Hz when the display has no better match at the current rate.
- **Changes:** A new window size is applied at most every two seconds, and only when it's a clear improvement. If you change the resolution or scale yourself, OpenDesk leaves that setting alone.

View-only viewers never change the display. OpenDesk also leaves the display alone in a Windows Remote Desktop session. If the display is duplicated or OpenDesk cannot verify its scale, it only matches resolution.

## Read the stats

- **Round trip** measures the time for a ping and reply over the control channel. It excludes display scanout and most of the video pipeline.
- **Host output**, **Frame rate** and **Rendered** describe the frames sent by the host, decoded by the viewer and rendered by the browser. Some browsers omit the rendered count. A large sustained difference during motion is worth investigating.
- **Lost packets** is cumulative for the current stream. **Recent loss** and **Frame drops** use changes since the previous sample. Older browsers can omit these counters.
- **Buffer**, **Encode** and **Decode** show average time spent at different stages. Avoid adding them to the round trip to estimate input latency. Measure input to screen separately.
- **Bitrate** is actual video traffic. A steady screen can need very little bandwidth. Compare the same moving scene at the same resolution, refresh rate, route and bitrate cap.
- **Data received** and **Data sent** are totals for the current session, rounded and to the byte. They include video, sound, input and control messages, whether the path is direct or relayed. They continue across automatic reconnects and start again when you open a new session or choose to reconnect. The browser counts them locally, and OpenDesk doesn't report them anywhere. They aren't billable TURN usage, because they leave out packet headers, relay overhead and whatever the relay exchanges with the host. A browser without WebRTC byte counters shows **Unavailable**.
- **Path** shows the selected WebRTC candidate pair. A network that cannot establish a direct path may need a relay. A connection needs both a working transport and an open control channel.

## Reproduce measurements

Run these from `host` on the machine being measured. The synthetic tests use a generated image. They measure the local video path, excluding the network and viewer. Run on an otherwise idle machine, repeat and compare median, p95 and dropped frames.

### Mac

```sh
go test -run '^$' -bench 'EncodeLatency|HighRefreshLatency' -benchtime=240x -count=2 ./internal/media/darwin
```

### Windows

Run in PowerShell from the local Windows session. The first two commands use synthetic frames. GPU submission can return before work finishes, so compare total times as well as encoding times.

```powershell
go test -run '^$' -bench 'HardwareEncoders|Conversion' -benchtime=240x -count=2 ./internal/media/windows
go test -run '^$' -bench 'PauseBetweenPolls' ./internal/media/encoding
```

The next two commands **capture the active desktop**. Use a test session with no private material on screen. The first compares encoding with no capture, blocking capture and capture that yields to the encoder. The second needs steady motion on every display refresh. It compares delivery against the updates the monitor could provide. A slow display can cause the high-refresh test to skip.

```powershell
$env:OPENDESK_LIVE_SCREEN = "1"
try {
  go test -tags screencapture -run '^$' -bench EncodingBesideTheCapture -benchtime=240x ./internal/media/windows
  go test -tags screencapture -run '^TestLiveFramePacing$' -count=1 -v ./internal/media/windows
} finally {
  Remove-Item Env:OPENDESK_LIVE_SCREEN
}
```

For browser measurements run `bun run e2e --server selfhost --project latency` from the repository root. The local test uses a moving pattern. Record the path and whether a real display or generated frames were used before comparing results.
