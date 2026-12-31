import { inputOnly } from "../input-messages.ts";
import { Desk, expect, test } from "./harness.ts";

test("plays the host's video over a verified connection", async ({ desk }) => {
  await desk.start();
  await desk.plays();
  const { state, answersVerified, errors, video } = await desk.read();
  expect(state).toEqual({
    status: "connected",
    route: "direct",
    relayed: false,
    canControl: true,
  });
  expect(answersVerified).toBe(1);
  expect(errors).toEqual([]);
  expect(video).toMatchObject({ width: 640, height: 360, muted: true });
  const [red = 0, green = 255, blue = 255] = video.color;
  expect(red).toBeGreaterThan(150);
  expect(green).toBeLessThan(90);
  expect(blue).toBeLessThan(90);
});

test("reports live stats", async ({ desk }) => {
  await desk.start();
  await desk.plays();
  await expect
    .poll(async () => (await desk.read()).stats, { timeout: 10_000 })
    .toMatchObject({ route: "direct", relayed: false, width: 640, height: 360 });
  await expect
    .poll(async () => (await desk.read()).stats?.fps, { timeout: 10_000 })
    .toBeGreaterThan(5);
  const { stats } = await desk.read();
  expect(stats?.kbps).toBeGreaterThan(0);
  expect(stats?.roundTripMs).toBeGreaterThan(0);
  expect(stats?.roundTripMs).toBeLessThan(500);
  expect(stats?.decodeMs).toBeGreaterThan(0);
  expect(stats?.dataUsage?.receivedBytes).toBeGreaterThan(0);
  expect(stats?.dataUsage?.sentBytes).toBeGreaterThan(0);
});

test("counts data to the end of the session without counting it twice", async ({ desk }) => {
  await desk.open();
  await desk.page.evaluate(() => {
    const peers: RTCPeerConnection[] = [];
    window.RTCPeerConnection = class extends RTCPeerConnection {
      constructor(configuration?: RTCConfiguration) {
        super(configuration);
        peers.push(this);
      }
    };
    Object.assign(window, { peers });
  });
  await desk.connect();
  await desk.plays();
  const { sampled, final, sentByHost } = await desk.page.evaluate(async () => {
    const { peers } = window as unknown as { peers: RTCPeerConnection[] };
    const sample = await new Promise<number>((resolve) => {
      const stop = window.harness.viewer.on("stats", ({ dataUsage }) => {
        stop();
        resolve(dataUsage?.receivedBytes ?? 0);
      });
    });
    await new Promise((resolve) => setTimeout(resolve, 500));
    const sent = await Promise.all(
      peers.map(async (peer) => {
        const totals: { receivedBytes: number; sentBytes: number }[] = [];
        (await peer.getStats()).forEach((entry: RTCTransportStats) => {
          if (entry.type !== "transport") return;
          totals.push({
            receivedBytes: entry.bytesReceived ?? 0,
            sentBytes: entry.bytesSent ?? 0,
          });
        });
        return totals[0] ?? { receivedBytes: 0, sentBytes: 0 };
      }),
    );
    window.harness.close();
    const usage = await window.harness.viewer.readDataUsage();
    return {
      sampled: sample,
      final: usage?.receivedBytes ?? 0,
      sentByHost: Math.max(...sent.map(({ sentBytes }) => sentBytes)),
    };
  });
  expect(sampled).toBeGreaterThan(0);
  expect(final).toBeGreaterThan(sampled);
  expect(final / sentByHost).toBeGreaterThan(0.95);
  expect(final / sentByHost).toBeLessThan(1.05);
});

test("tells the host how much room the picture has", async ({ desk }) => {
  const viewports = async () =>
    (await desk.read()).control.filter(({ type }) => type === "viewport");
  await desk.start();
  await desk.plays();
  const before = { type: "viewport", width: 640, height: 480 };
  expect(await viewports()).toEqual([before]);
  await desk.page.evaluate(() => {
    const surface = document.getElementById("surface");
    if (surface) surface.style.width = "500px";
  });
  await expect.poll(viewports).toEqual([before, { ...before, width: 500 }]);
});

test("delivers mouse, wheel and keyboard input", async ({ desk }) => {
  const { page } = desk;
  await desk.start();
  await desk.plays();
  await page.mouse.move(320, 240);
  await expect
    .poll(async () => (await desk.read()).packets.at(-1))
    .toMatchObject({
      kind: "absolute",
      x: 32_768,
      y: 32_768,
    });
  await page.mouse.move(160, 150);
  await expect
    .poll(async () => (await desk.read()).packets.at(-1))
    .toMatchObject({
      x: 16_384,
      y: 16_384,
    });
  await page.mouse.down();
  await page.mouse.up();
  await page.mouse.down({ button: "right" });
  await page.mouse.up({ button: "right" });
  await page.mouse.wheel(0, 120);
  await page.keyboard.down("Backspace");
  await page.keyboard.down("Backspace");
  await page.keyboard.up("Backspace");
  await page.keyboard.down("KeyW");
  await page.evaluate(() => (document.activeElement as HTMLElement).blur());
  await expect
    .poll(async () => (await desk.read()).control.filter(({ type }) => type === "release"))
    .toHaveLength(1);
  const { control } = await desk.read();
  const at = { x: 16_384, y: 16_384 };
  expect(inputOnly(control)).toEqual([
    { type: "button", button: 0, down: true, ...at },
    { type: "button", button: 0, down: false, ...at },
    { type: "button", button: 2, down: true, ...at },
    { type: "button", button: 2, down: false, ...at },
    { type: "wheel", dx: 0, dy: 120 },
    { type: "key", code: "Backspace", down: true },
    { type: "key", code: "Backspace", down: true },
    { type: "key", code: "Backspace", down: false },
    { type: "key", code: "KeyW", down: true },
    { type: "release" },
  ]);
});

test("switches to relative movement while the pointer is locked", async ({ desk }) => {
  const { page } = desk;
  await desk.start();
  await desk.plays();
  await page.mouse.click(320, 240);
  await page.evaluate(() => document.getElementById("surface")?.requestPointerLock());
  await expect.poll(() => page.evaluate(() => document.pointerLockElement?.id)).toBe("surface");
  await page.mouse.move(350, 250);
  await page.mouse.move(400, 260);
  await expect.poll(async () => (await desk.read()).packets.at(-1)?.kind).toBe("relative");
  await page.evaluate(() => document.exitPointerLock());
});

test("sends no input with a view-only grant", async ({ desk }) => {
  await desk.start("/", ["view"]);
  await desk.plays();
  await desk.page.mouse.click(320, 240);
  await desk.page.keyboard.press("KeyA");
  await desk.page.waitForTimeout(300);
  const { state, packets, control } = await desk.read();
  expect(state).toMatchObject({ canControl: false });
  expect(packets).toEqual([]);
  expect(inputOnly(control)).toEqual([]);
});

test("refuses an offer whose fingerprint was swapped", async ({ desk }) => {
  await desk.start("/tampering");
  await desk.reaches("closed");
  await expect.poll(async () => (await desk.read()).ends).toEqual(["tampered"]);
  const { state, states, errors, answersVerified, video } = await desk.read();
  expect(state).toEqual({ status: "closed", reason: "tampered" });
  expect(states).toEqual(["connecting", "closed"]);
  expect(errors).toEqual(["tampered"]);
  expect(answersVerified).toBe(0);
  expect(video.width).toBe(0);
});

test("reconnects after the host's peer connection drops", async ({ desk }) => {
  await desk.start();
  await desk.plays();
  await desk.page.evaluate(() => window.harness.dropPeer());
  await expect.poll(async () => (await desk.read()).answersVerified, { timeout: 15_000 }).toBe(2);
  await desk.plays();
  const { states, errors } = await desk.read();
  expect(states).toEqual(["connecting", "connected", "reconnecting", "reconnecting", "connected"]);
  expect(errors).toEqual(["connection-lost"]);
});

test("keeps focus and keys through a reconnect", async ({ desk }) => {
  const { page } = desk;
  await desk.start();
  await desk.plays();
  await page.evaluate(() => {
    document.addEventListener("keydown", () => document.body.classList.add("saw-key"));
  });
  await page.mouse.click(320, 240);
  await page.evaluate(() => {
    const surface = document.getElementById("surface");
    window.harness.onState("reconnecting", () =>
      surface?.dispatchEvent(
        new KeyboardEvent("keydown", { code: "KeyB", bubbles: true, cancelable: true }),
      ),
    );
    window.harness.dropPeer();
  });
  await expect.poll(async () => (await desk.read()).answersVerified, { timeout: 15_000 }).toBe(2);
  await desk.plays();
  expect(await page.evaluate(() => document.activeElement?.id)).toBe("surface");
  await page.keyboard.press("KeyC");
  const codes = async () =>
    (await desk.read()).control.flatMap((message) => (message.type === "key" ? message.code : []));
  await expect.poll(codes).toEqual(["KeyC", "KeyC"]);
  expect(await page.evaluate(() => document.body.classList.contains("saw-key"))).toBe(false);
});

test("lets the page take a shortcut before it is sent", async ({ desk }) => {
  const { page } = desk;
  await desk.start();
  await desk.plays();
  await page.mouse.click(320, 240);
  await page.locator("#surface").evaluate((surface: HTMLElement) => {
    surface.addEventListener(
      "keydown",
      (event) => {
        if (event.code !== "KeyM" || !event.ctrlKey || !event.altKey || !event.shiftKey) return;
        event.preventDefault();
        event.stopImmediatePropagation();
        surface.blur();
      },
      { capture: true },
    );
  });
  await page.keyboard.press("Control+Alt+Shift+KeyM");
  const input = async () =>
    (await desk.read()).control.flatMap((message) => {
      if (message.type === "key") return message.code;
      return message.type === "release" ? "release" : [];
    });
  await expect.poll(input).toEqual(["ControlLeft", "AltLeft", "ShiftLeft", "release"]);
  expect(await page.evaluate(() => document.activeElement === document.body)).toBe(true);
});

test("sends Escape without closing the dialog around it", async ({ desk }) => {
  const { page } = desk;
  await desk.open();
  await page.evaluate(() => {
    const dialog = document.createElement("dialog");
    const surface = document.getElementById("surface");
    document.body.append(dialog);
    if (surface) dialog.append(surface);
    dialog.showModal();
  });
  await desk.connect();
  await desk.plays();
  await page.locator("#surface").click();
  await page.keyboard.press("Escape");
  await expect
    .poll(async () => (await desk.read()).control)
    .toContainEqual({ type: "key", code: "Escape", down: true });
  expect(await page.locator("dialog").evaluate((dialog: HTMLDialogElement) => dialog.open)).toBe(
    true,
  );
});

test("releases a button when the pointer lock ends while it is held", async ({ desk }) => {
  const { page } = desk;
  await desk.start();
  await desk.plays();
  await page.evaluate(() => document.getElementById("surface")?.requestPointerLock());
  await expect.poll(() => page.evaluate(() => document.pointerLockElement?.id)).toBe("surface");
  await page.mouse.move(300, 200);
  await page.mouse.down();
  await page.evaluate(() => document.exitPointerLock());
  const buttons = async () =>
    (await desk.read()).control.flatMap((message) =>
      message.type === "button" ? message.down : [],
    );
  await expect.poll(buttons).toEqual([true, false]);
  await page.mouse.move(800, 600);
  await page.mouse.up();
  await page.waitForTimeout(200);
  expect(await buttons()).toEqual([true, false]);
});

test("locks the pointer inside a shadow root", async ({ desk }) => {
  const { page } = desk;
  const failures: string[] = [];
  page.on("pageerror", ({ message }) => failures.push(message));
  await desk.open();
  await page.evaluate(() => {
    const host = document.createElement("section");
    host.id = "shadow-host";
    const surface = document.getElementById("surface");
    const video = document.getElementById("video");
    Object.assign(surface?.style ?? {}, { width: "640px", height: "480px" });
    Object.assign(video?.style ?? {}, { width: "100%", height: "100%" });
    document.body.append(host);
    if (surface) host.attachShadow({ mode: "open" }).append(surface);
  });
  await desk.connect();
  await desk.plays();
  await page.mouse.click(320, 240);
  await page.locator("#surface").evaluate((surface) => surface.requestPointerLock());
  await expect.poll(() => page.evaluate(() => document.pointerLockElement?.id)).toBe("shadow-host");
  await page.mouse.move(350, 250);
  await page.mouse.move(400, 260);
  await page.mouse.down();
  await page.mouse.up();
  await expect.poll(async () => (await desk.read()).packets.at(-1)?.kind).toBe("relative");
  await expect
    .poll(async () => (await desk.read()).control.filter(({ type }) => type === "button"))
    .toHaveLength(4);
  expect(failures).toEqual([]);
});

test("follows object-position", async ({ desk }) => {
  const { page } = desk;
  await desk.open();
  await page.locator("#video").evaluate((video) => {
    video.style.objectPosition = "right 0px bottom 20px";
  });
  await desk.connect();
  await desk.plays();
  await page.mouse.move(320, 280);
  await expect
    .poll(async () => (await desk.read()).packets.at(-1))
    .toMatchObject({ x: 32_768, y: 32_768 });
});

test("starts blocked playback with a tap", async ({ browser, serverUrl }) => {
  const context = await browser.newContext({ hasTouch: true, permissions: ["microphone"] });
  const desk = new Desk(await context.newPage(), serverUrl);
  await desk.open();
  await desk.page.locator("#video").evaluate((video: HTMLVideoElement) => {
    const play = video.play.bind(video);
    let hasTapped = false;
    window.addEventListener("pointerup", () => (hasTapped = true), { capture: true });
    Object.defineProperty(video, "autoplay", { value: false, writable: true });
    video.play = () =>
      hasTapped ? play() : Promise.reject(new DOMException("needs a gesture", "NotAllowedError"));
  });
  await desk.connect();
  await desk.reaches("connected");
  await expect.poll(async () => (await desk.read()).errors).toEqual(["playback-blocked"]);
  await desk.page.touchscreen.tap(320, 240);
  await desk.plays();
  expect((await desk.read()).errors).toEqual(["playback-blocked"]);
  await context.close();
});

test("tells the host when the viewer closes", async ({ desk }) => {
  await desk.start();
  await desk.plays();
  await desk.page.evaluate(() => window.harness.close());
  await expect.poll(async () => (await desk.read()).ends).toEqual(["viewer-left"]);
  expect((await desk.read()).state).toEqual({ status: "closed", reason: "viewer-left" });
});
