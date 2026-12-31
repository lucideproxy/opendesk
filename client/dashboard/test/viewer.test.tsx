import { type FakeSession, newLogin, resetSdk, sessions } from "./support/fake-sdk.ts";
import { afterEach, beforeEach, describe, expect, jest, mock, test } from "bun:test";
import { OpenDeskError } from "@opendesk/client";
import { act } from "react";
import { json, refusal, serve } from "./support/fake-server.ts";
import {
  button,
  cleanup,
  click,
  find,
  pointerClick,
  render,
  see,
  settle,
  text,
  until,
} from "./support/ui.tsx";

const { Viewer } = await import("../src/screens/viewer/viewer.tsx");
const { setSessionCheck } = await import("../src/api/session-check.ts");
const { HIDE_AFTER_MS } = await import("../src/screens/viewer/use-auto-hide.ts");

const HOST_KEY = "H".repeat(42) + "A";
const studio = {
  id: "machine-0000000001",
  name: "Studio Mac",
  platform: "macos",
  hostKey: HOST_KEY,
  online: true,
  lastSeenAt: null,
};
const ROUTES = ["cloudflare", "coturn", "direct"] as const;
const connected = { status: "connected", route: "cloudflare", relayed: true, canControl: true };

function openSession(): FakeSession {
  const open = sessions.filter((session) => !session.closed);
  if (open.length !== 1 || !open[0]) throw new Error(`${open.length} open sessions`);
  return open[0];
}

const signOut = mock(() => Promise.resolve());

function renderViewer(): Promise<void> {
  const login = newLogin();
  return render(<Viewer machineId={studio.id} login={login} routes={ROUTES} onSignOut={signOut} />);
}

async function openViewer(): Promise<FakeSession> {
  await renderViewer();
  await until(() => sessions.some((session) => !session.closed), "a session");
  return openSession();
}

function emit(name: string, value: unknown): Promise<void> {
  return settle(() => openSession().emit(name, value));
}

function surface(): HTMLElement {
  const element = document.querySelector<HTMLElement>('[role="application"]');
  if (!element) throw new Error("no input surface");
  return element;
}

function during(work: () => unknown): Promise<void> {
  return act(async () => {
    work();
    await Promise.resolve();
  });
}

function statsText(): string {
  return document.querySelector("aside")?.textContent ?? "";
}

async function choose(label: string, option: string): Promise<void> {
  const name = [...document.querySelectorAll("label")].find((node) => node.textContent === label);
  const select = document.getElementById(name?.htmlFor ?? "") as HTMLSelectElement | null;
  const wanted = [...(select?.options ?? [])].find((node) => node.textContent === option);
  if (!select || !wanted) throw new Error(`no ${option} in ${label}`);
  await settle(() => {
    select.value = wanted.value;
    select.dispatchEvent(new Event("change", { bubbles: true }));
  });
}

beforeEach(() => {
  resetSdk();
  localStorage.clear();
  signOut.mockClear();
  serve({
    "GET /api/machines": () => json([studio]),
    "POST /api/devices": () => json({}, 201),
  });
});
afterEach(cleanup);

function sendAsOptions() {
  const label = [...document.querySelectorAll("label")].find(
    ({ textContent }) => textContent === "Send as",
  );
  const select = document.getElementById(label?.htmlFor ?? "") as HTMLSelectElement;
  return [...select.options].map(({ textContent }) => textContent);
}

function serveWindows() {
  serve({
    "GET /api/machines": () => json([{ ...studio, name: "Den PC", platform: "windows" }]),
    "POST /api/devices": () => json({}, 201),
  });
}

describe("viewer", () => {
  test("connects a browser the account has never seen, once it is registered", async () => {
    const registration = Promise.withResolvers<Response>();
    const calls = serve({
      "GET /api/machines": () => json([studio]),
      "POST /api/devices": () => registration.promise,
    });
    await renderViewer();
    await until(() => calls.some(({ method }) => method === "POST"), "the registration");
    await settle();
    expect(sessions).toEqual([]);
    registration.resolve(json({}, 201));
    await until(() => sessions.some((session) => !session.closed), "a session");
    const { options } = openSession();
    expect(options.hostKey).toBe(HOST_KEY);
    expect(await options.getGrant({ viewerKey: "vk" })).toBe(`grant:${studio.id}:vk`);
  });

  test("registers again when the first try failed", async () => {
    let attempts = 0;
    serve({
      "GET /api/machines": () => json([studio]),
      "POST /api/devices": () => {
        attempts += 1;
        return attempts === 1 ? refusal(500, "internal", "Out of order.") : json({}, 201);
      },
    });
    await renderViewer();
    await see("Out of order.");
    expect(sessions).toEqual([]);
    await click(button("Try again"));
    await until(() => sessions.some((session) => !session.closed), "a session");
  });

  test("says when the machine isn't in the account", async () => {
    serve({ "GET /api/machines": () => json([]) });
    await renderViewer();
    await see("That machine isn't in your account");
  });

  test("names the route being tried, then gets out of the way", async () => {
    await openViewer();
    await see("Connecting to Studio Mac");
    await emit("state", { status: "connecting", route: "coturn" });
    await see("Trying the coturn relay.");
    await emit("state", connected);
    await until(() => !text().includes("Connecting to Studio Mac"), "the overlay to close");
    await emit("state", { status: "reconnecting", route: "direct", retry: 2 });
    await see("Attempt 2, trying a direct connection.");
  });

  test("marks each route as tried, being tried or still waiting", async () => {
    await openViewer();
    await emit("state", { status: "connecting", route: "cloudflare" });
    await emit("state", { status: "connecting", route: "coturn" });
    const rows = [...document.querySelectorAll('ul[aria-label="Routes"] li')];
    expect(rows.map((row) => row.textContent)).toEqual([
      "Cloudflare relayDidn't connect",
      "Coturn relayTrying",
      "DirectWaiting",
    ]);
  });

  test("offers to reconnect when someone ended the session", async () => {
    const first = await openViewer();
    await emit("state", connected);
    await emit("state", { status: "closed", reason: "access-removed" });
    await see("You were disconnected");
    await click(button("Reconnect"));
    expect(openSession()).not.toBe(first);
    expect(signOut).not.toHaveBeenCalled();
  });

  test("offers to sign in again when the machine refuses this browser", async () => {
    await openViewer();
    await emit("state", { status: "closed", reason: "unauthorized" });
    await see("This browser lost access");
    expect(text()).toContain("Sign in again to connect to Studio Mac.");
    const buttons = [...document.querySelectorAll("[data-overlay] button")];
    expect(buttons.map(({ textContent }) => textContent)).toEqual(["Sign in again"]);
    expect(signOut).not.toHaveBeenCalled();
    await click(button("Sign in again"));
    expect(signOut).toHaveBeenCalledTimes(1);
  });

  test.each(["access-removed", "server-unreachable", "unauthorized"])(
    "checks the sign-in after %s",
    async (reason) => {
      const check = mock(() => Promise.resolve());
      const stop = setSessionCheck(check);
      await openViewer();
      await emit("state", { status: "closed", reason: "host-offline" });
      expect(check).not.toHaveBeenCalled();
      await emit("state", { status: "closed", reason });
      expect(check).toHaveBeenCalledTimes(1);
      stop();
    },
  );

  test("lists what was tried when no route works, and retries", async () => {
    const first = await openViewer();
    await emit("state", {
      status: "closed",
      reason: "routes-failed",
      triedRoutes: [
        { route: "cloudflare", reason: "timeout" },
        { route: "direct", reason: "connection-failed" },
      ],
    });
    await see("Couldn't reach Studio Mac");
    expect(text()).toContain("No answer in time");
    expect(text()).toContain("Couldn't connect");
    await click(button("Try again"));
    await see("Connecting to Studio Mac");
    expect(first.closed).toBe(true);
    expect(openSession()).not.toBe(first);
  });

  test("view only changes the running session", async () => {
    await openViewer();
    await emit("state", connected);
    await click(button("View only"));
    expect(surface().hasAttribute("inert")).toBe(true);
    expect(button("Lock pointer").disabled).toBe(true);
  });

  test("gives the keyboard back to the screen when view only is switched off", async () => {
    await openViewer();
    await emit("state", connected);
    await pointerClick(button("View only"));
    expect(document.activeElement).toBe(document.body);
    await pointerClick(button("View only"));
    expect(surface().hasAttribute("inert")).toBe(false);
    expect(document.activeElement).toBe(surface());
  });

  test("the keyboard shortcut still focuses the controls without a second toolbar row", async () => {
    await openViewer();
    await emit("state", connected);
    const controls = find('[role="group"]', "Session controls");
    const shortcut = new KeyboardEvent("keydown", {
      code: "KeyM",
      altKey: true,
      shiftKey: true,
      ctrlKey: true,
      bubbles: true,
      cancelable: true,
    });
    await settle(() => surface().dispatchEvent(shortcut));
    expect(shortcut.defaultPrevented).toBe(true);
    expect(controls.contains(document.activeElement)).toBe(true);
    expect(controls.textContent).not.toContain("Ctrl+Alt+Shift+M");
    const description = surface().getAttribute("aria-describedby");
    expect(document.getElementById(description ?? "")?.textContent).toContain("Ctrl+Alt+Shift+M");
  });

  test("gives the keyboard back to the screen when the mouse closes the quality panel", async () => {
    await openViewer();
    await emit("state", connected);
    await pointerClick(button("Quality"));
    await until(() => text().includes("Bitrate"), "the quality panel");
    await pointerClick(button("Quality"));
    await until(() => !text().includes("Bitrate"), "the quality panel to close");
    expect(document.activeElement).toBe(surface());
  });

  test("leaves focus on Quality when the keyboard closes its panel", async () => {
    await openViewer();
    await emit("state", connected);
    button("Quality").focus();
    await click(button("Quality"));
    await until(() => text().includes("Bitrate"), "the quality panel");
    await click(button("Quality"));
    await until(() => !text().includes("Bitrate"), "the quality panel to close");
    expect(document.activeElement).toBe(button("Quality"));
  });

  test("resolution, frame rate and bitrate change the running session and are remembered", async () => {
    const session = await openViewer();
    await emit("state", connected);
    await click(button("Quality"));
    await choose("Resolution", "1080p");
    await choose("Frame rate", "120 fps");
    await choose("Bitrate", "50 Mbps");
    const chosen = {
      maxWidth: 1920,
      maxHeight: 1080,
      keepSize: true,
      maxFps: 120,
      maxKbps: 50_000,
    };
    expect(session.settingsUpdates.at(-1)).toEqual(chosen);
    expect(openSession()).toBe(session);

    await cleanup();
    const later = await openViewer();
    expect(later).not.toBe(session);
    expect(later.options.settings).toEqual(chosen);
    await click(button("Quality"));
    await choose("Resolution", "Automatic");
    expect(later.settingsUpdates.at(-1)).toMatchObject({
      maxWidth: 3840,
      maxHeight: 2160,
      keepSize: false,
    });
  });

  test("Auto lowers the limits without reconnecting and respects a manual override", async () => {
    const session = await openViewer();
    await emit("state", connected);
    await click(button("Quality"));
    const pressure = { fps: 45, packetLossRate: 0.1, jitterBufferMs: 90, roundTripMs: 120 };
    for (let i = 0; i < 4; i++) await emit("stats", pressure);
    expect(session.settingsUpdates.at(-1)).toMatchObject({
      maxFps: 30,
      maxKbps: 5000,
      keepSize: false,
    });
    await choose("Resolution", "Native");
    expect(text()).toContain("4096 pixels");
    const manual = { maxWidth: 7680, maxHeight: 4320, keepSize: true, maxFps: 30, maxKbps: 5000 };
    for (let i = 0; i < 4; i++) await emit("stats", pressure);
    expect(session.settingsUpdates.at(-1)).toEqual(manual);
    await choose("Quality mode", "Auto");
    expect(session.settingsUpdates.at(-1)).toMatchObject({
      maxFps: 60,
      maxKbps: 20_000,
      keepSize: false,
    });
    await choose("Quality mode", "Manual");
    expect(session.settingsUpdates.at(-1)).toEqual(manual);
    expect(openSession()).toBe(session);
  });

  test("editing bitrate after Auto scales down preserves adaptive sizing", async () => {
    const session = await openViewer();
    await emit("state", connected);
    await click(button("Quality"));
    for (let i = 0; i < 2; i++)
      await emit("stats", { fps: 45, packetLossRate: 0.1, roundTripMs: 120 });
    await choose("Bitrate", "5 Mbps");
    expect(session.settingsUpdates.at(-1)).toMatchObject({
      keepSize: false,
      maxFps: 60,
      maxKbps: 5000,
    });
  });

  test("automatic resolution settles on a standard size and leaves a chosen one alone", async () => {
    const session = await openViewer();
    await emit("state", connected);
    await click(button("Quality"));
    const odd = { fps: 11, roundTripMs: 18, width: 1786, height: 1158 };
    const measure = async () => {
      for (let i = 0; i < 3; i++) await emit("stats", odd);
    };
    const fullHd = { maxWidth: 1920, maxHeight: 1080, keepSize: false };
    await measure();
    expect(session.settingsUpdates.at(-1)).toMatchObject({ ...fullHd, maxFps: 60 });
    await choose("Bitrate", "35 Mbps");
    expect(session.settingsUpdates.at(-1)).toMatchObject({ ...fullHd, maxKbps: 35_000 });
    await choose("Resolution", "4K");
    await measure();
    const largest = { maxWidth: 3840, maxHeight: 2160 };
    expect(session.settingsUpdates.at(-1)).toMatchObject({ ...largest, keepSize: true });
    await choose("Resolution", "Automatic");
    expect(session.settingsUpdates.at(-1)).toMatchObject({ ...largest, keepSize: false });
    await measure();
    expect(session.settingsUpdates.at(-1)).toMatchObject(fullHd);
    await click(button("View only"));
    expect(session.settingsUpdates.at(-1)).toMatchObject(fullHd);
    expect(openSession()).toBe(session);
  });

  test("Fill changes the picture without reconnecting or changing the stream", async () => {
    const session = await openViewer();
    await emit("state", connected);
    await click(button("Quality"));
    const video = document.querySelector("video");
    expect(video?.style.objectFit).toBe("contain");
    const changes = session.settingsUpdates.length;
    await choose("Display", "Fill");
    expect(video?.style.objectFit).toBe("cover");
    expect(openSession()).toBe(session);
    expect(session.settingsUpdates).toHaveLength(changes);
    await cleanup();
    await openViewer();
    expect(document.querySelector("video")?.style.objectFit).toBe("cover");
    await click(button("Quality"));
    await choose("Display", "Fit");
    expect(document.querySelector("video")?.style.objectFit).toBe("contain");
  });

  test("ignores remembered settings it does not know", async () => {
    localStorage.setItem("opendesk.stream", '{"resolution":"9000p","frameRate":"30"}');
    expect((await openViewer()).options.settings).toEqual({ maxFps: 30, maxKbps: 20_000 });
    await cleanup();
    localStorage.setItem("opendesk.stream", "not json");
    expect((await openViewer()).options.settings).toEqual({ maxFps: 60, maxKbps: 20_000 });
  });

  describe("controller", () => {
    test("starts off every time, even after it was on before", async () => {
      serveWindows();
      expect((await openViewer()).gamepad).toBeNull();
      await emit("state", connected);
      await click(button("Controller"));
      expect(sendAsOptions()).toEqual(["Off", "Xbox", "PlayStation", "Keyboard and mouse"]);
      await choose("Send as", "Xbox");
      expect(openSession().gamepad).toBe("xbox");
      expect(button("Controller").getAttribute("aria-pressed")).toBe("true");
      await choose("Send as", "Off");
      expect(openSession().gamepad).toBeNull();
      await choose("Send as", "PlayStation");
      await cleanup();
      expect((await openViewer()).gamepad).toBeNull();
    });

    test("offers a Mac only the mapped controls and says apps see no controller", async () => {
      await openViewer();
      await emit("state", connected);
      await click(button("Controller"));
      expect(sendAsOptions()).toEqual(["Off", "Keyboard and mouse"]);
      expect(document.querySelector("optgroup")?.label).toBe("Mapped controls");
      await choose("Send as", "Keyboard and mouse");
      await emit("gamepad", { mode: "keyboard", controller: "connected", host: "ready" });
      expect(text()).toContain("Apps won't see a controller.");
    });

    test("explains a missing driver and a missing controller", async () => {
      serveWindows();
      await openViewer();
      await emit("state", connected);
      await click(button("Controller"));
      await choose("Send as", "Xbox");
      const report = { mode: "xbox", controller: "missing", host: "driver-missing" };
      await emit("gamepad", report);
      expect(text()).toContain("Den PC doesn't have the ViGEmBus driver.");
      await emit("gamepad", { ...report, host: "ready" });
      expect(text()).toContain("Press a button on your controller.");
      await emit("gamepad", { ...report, controller: "connected", host: "ready" });
      expect(text()).toContain("Den PC sees a controller.");
    });

    test("can't be used without control", async () => {
      await openViewer();
      await emit("state", connected);
      await click(button("Controller"));
      await choose("Send as", "Keyboard and mouse");
      await click(button("View only"));
      expect(openSession().gamepad).toBeNull();
      expect(button("Controller").disabled).toBe(true);
      await click(button("View only"));
      await emit("state", { ...connected, canControl: false });
      expect(button("Controller").disabled).toBe(true);
    });
  });

  test("keeps the controls on screen while the quality panel is open", async () => {
    const session = await openViewer();
    const controls = find('[role="group"]', "Session controls");
    jest.useFakeTimers();
    try {
      await during(() => session.emit("state", connected));
      await during(() => button("Quality").click());
      await during(() => jest.advanceTimersByTime(HIDE_AFTER_MS));
      expect(controls.dataset["visible"]).toBe("true");
      await during(() => button("Quality").click());
      await during(() => jest.advanceTimersByTime(HIDE_AFTER_MS));
      expect(controls.dataset["visible"]).toBe("false");
    } finally {
      jest.useRealTimers();
    }
  });

  test("shows remote keys while the phone keyboard is open", async () => {
    const session = await openViewer();
    await emit("state", connected);
    await click(button("Keyboard"));
    await click(button("Escape"));
    await click(button("Command"));
    expect(session.pressedKeys).toEqual(["Escape"]);
    expect(button("Command").getAttribute("aria-pressed")).toBe("true");
    expect(button("Shift").getAttribute("aria-pressed")).toBe("false");
    await click(button("View only"));
    expect(session.keyboard.open).toBe(false);
    expect(document.querySelector('[aria-label="Remote keys"]')).toBeNull();
    expect(document.querySelector('[aria-label="Keyboard"]')).toBeNull();
  });

  test("names the remote keys after a PC's when the computer is one", async () => {
    serve({
      "GET /api/machines": () => json([{ ...studio, platform: "windows" }]),
      "POST /api/devices": () => json({}, 201),
    });
    await openViewer();
    await emit("state", connected);
    await click(button("Keyboard"));
    await click(button("Windows key"));
    expect(button("Windows key").getAttribute("aria-pressed")).toBe("true");
    expect(button("Alt").textContent).toBe("alt");
    expect(document.querySelector('[aria-label="Command"]')).toBeNull();
  });

  test("shows route, path, latency, frame rate, bitrate and loss", async () => {
    await openViewer();
    await emit("state", connected);
    await click(button("Stats"));
    await emit("stats", {
      route: "cloudflare",
      relayed: true,
      roundTripMs: 23.4,
      fps: 59.6,
      sentFps: 60,
      renderedFps: 58,
      frameDropRate: 0.033,
      packetLossRate: 0.004,
      kbps: 8420,
      packetsLost: 3,
      jitterBufferMs: null,
      decodeMs: 2.25,
      encodeMs: 4,
      width: 2560,
      height: 1440,
      dataUsage: { receivedBytes: 1_234_000_000, sentBytes: 999_600 },
    });
    const panel = document.querySelector("aside")?.textContent ?? "";
    for (const part of ["Cloudflare relay", "Relayed", "23 ms", "60 fps", "8.4 Mbps"]) {
      expect(panel).toContain(part);
    }
    expect(panel).toContain("Lost packets3");
    expect(panel).toContain("Rendered58 fps");
    expect(panel).toContain("Frame drops3.3%");
    expect(panel).toContain("Recent loss0.4%");
    expect(panel).toContain("2560 × 1440");
    expect(panel).toContain("Data received1.2 GB 1,234,000,000 bytes");
    expect(panel).toContain("Data sent1.0 MB 999,600 bytes");
    expect(panel).toContain("counted by this browser");
    expect(panel).toContain("Relay providers count and bill their own traffic");
  });

  test("shows data totals rounded and to the byte, or that the browser has none", async () => {
    await openViewer();
    await emit("state", connected);
    await click(button("Stats"));
    const sample = { route: "direct", kbps: 0, fps: 0, packetsLost: 0, width: 1, height: 1 };
    for (const dataUsage of [undefined, null]) {
      await emit("stats", { ...sample, dataUsage });
      expect(statsText()).toContain("Data receivedUnavailable");
      expect(statsText()).toContain("Data sentUnavailable");
    }
    await emit("stats", { ...sample, dataUsage: { receivedBytes: 1, sentBytes: 999 } });
    expect(statsText()).toContain("Data received1 byteData");
    expect(statsText()).toContain("Data sent999 bytesLost");
    await emit("stats", {
      ...sample,
      dataUsage: { receivedBytes: 45_670, sentBytes: 345_600_000 },
    });
    expect(statsText()).toContain("Data received45.7 kB 45,670 bytes");
    expect(statsText()).toContain("Data sent346 MB 345,600,000 bytes");
  });

  test("tries sound when the computer shares it and remembers an explicit mute", async () => {
    const session = await openViewer();
    await emit("state", connected);
    expect(text()).not.toContain("Sound");
    await emit("sound", { available: true, muted: true });
    expect(session.sound.muted).toBe(false);
    expect(button("Sound").getAttribute("aria-pressed")).toBe("true");
    await pointerClick(button("Sound"));
    expect(document.activeElement).toBe(surface());
    expect(session.sound.muted).toBe(true);
    expect(localStorage.getItem(`opendesk.muted.${studio.id}`)).toBe("yes");
    await emit("sound", { available: false, muted: true });
    await emit("sound", { available: true, muted: true });
    expect(session.sound.muted).toBe(true);
  });

  test("leaves a previously muted machine silent until manually unmuted", async () => {
    localStorage.setItem(`opendesk.muted.${studio.id}`, "yes");
    const session = await openViewer();
    await emit("state", connected);
    await emit("sound", { available: true, muted: true });
    expect(session.sound.muted).toBe(true);
    await click(button("Sound"));
    expect(session.sound.muted).toBe(false);
    expect(localStorage.getItem(`opendesk.muted.${studio.id}`)).toBeNull();
  });

  test("says that the browser held the sound back until it is switched again", async () => {
    await openViewer();
    await emit("state", connected);
    await emit("sound", { available: true, muted: true });
    await emit("sound", { available: true, muted: true });
    expect(button("Sound").getAttribute("aria-pressed")).toBe("false");
    await emit("error", new OpenDeskError("sound-blocked", "The browser did not start it"));
    await see("The browser held the sound back.");
    await click(button("Sound"));
    expect(text()).not.toContain("The browser held the sound back.");
  });

  test("stops saying the video is held back once it plays", async () => {
    await openViewer();
    await emit("state", connected);
    await emit("notice", { code: "input-permission-missing" });
    await emit("error", new OpenDeskError("playback-blocked", "The browser did not start it"));
    await see("The browser held the video back.");
    await settle(() => document.querySelector("video")?.dispatchEvent(new Event("playing")));
    expect(text()).not.toContain("The browser held the video back.");
    expect(text()).toContain("clicks and keys do nothing");
  });

  test("warns when the computer has not allowed control", async () => {
    await openViewer();
    await emit("state", connected);
    await emit("notice", { code: "input-permission-missing" });
    await see("clicks and keys do nothing");
    await click(button("Dismiss"));
    expect(text()).not.toContain("clicks and keys do nothing");
  });
});
