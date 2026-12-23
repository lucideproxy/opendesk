import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { type ControlFromHost, encodePointer, MAX_CURSOR_SHAPES } from "@dididesk/protocol";
import control from "../../../../shared/fixtures/control.json";
import { CursorState } from "../../src/cursor/cursor-state.ts";
import { defineValue } from "./support/page.ts";
import { until } from "./support/until.ts";
import { setStage, type ViewOptions } from "./support/viewer.ts";

type ShapeMessage = Extract<ControlFromHost, { type: "cursor-shape" }>;

const PICTURE_CENTER = { clientX: 400, clientY: 300 };
const BLACK_BAR = { clientX: 400, clientY: 10 };
const HOST_CENTER = { x: 32_768, y: 32_768 };

function imageOfSize(width: number, height: number): string {
  const image = control.fromHost.find(({ type }) => type === "cursor-shape")?.image;
  if (!image) throw new Error("the fixtures have no cursor shape");
  const bytes = Uint8Array.fromBase64(image);
  const header = new DataView(bytes.buffer);
  header.setUint32(16, width);
  header.setUint32(20, height);
  return bytes.toBase64();
}

function shapeMessage(id: number, change: Partial<ShapeMessage> = {}): ShapeMessage {
  const size = { width: 16, height: 20, hotspotX: 4, hotspotY: 6 };
  return { type: "cursor-shape", id, ...size, image: imageOfSize(32, 40), ...change };
}

let stage: Awaited<ReturnType<typeof setStage>>;
let decoded: number;
beforeEach(async () => {
  stage = await setStage();
  decoded = 0;
  defineValue(globalThis, "createImageBitmap", () => {
    decoded += 1;
    return Promise.resolve({ width: 16, height: 20 });
  });
  defineValue(canvasPrototype(), "getBoundingClientRect", function rect(this: HTMLElement) {
    const [, x = "0", y = "0"] =
      /translate\((-?[\d.e-]+)px, (-?[\d.e-]+)px\)/.exec(this.style.transform) ?? [];
    return { left: Number(x), top: Number(y) };
  });
});
afterEach(() => stage.strike());

function canvasPrototype(): object {
  return Object.getPrototypeOf(document.createElement("canvas")) as object;
}

function overlay(): HTMLElement | null {
  return document.querySelector("canvas");
}

function overlayPosition(): { x: number; y: number } | null {
  const element = overlay();
  if (!element || element.style.visibility !== "visible") return null;
  const [, x, y] = /translate\(([-\d.e]+)px, ([-\d.e]+)px\)/.exec(element.style.transform) ?? [];
  return { x: Math.round(Number(x)), y: Math.round(Number(y)) };
}

function overlayClip(): number[] {
  const { clipPath = "" } = overlay()?.style ?? {};
  return (clipPath.match(/[\d.]+(?=px)/g) ?? []).map(Number);
}

async function watch(options: ViewOptions = {}) {
  const viewer = stage.view(options);
  await viewer.reaches("connected");
  return viewer;
}

function tell(...messages: ControlFromHost[]): void {
  for (const message of messages) stage.host.peer.control.deliver(message);
  stage.page.frames.tick();
}

function moveHostCursor(sequence: number, { x, y } = HOST_CENTER): void {
  const { buffer } = encodePointer({ kind: "absolute", sequence, x, y });
  stage.host.peer.pointer.dispatchEvent(new MessageEvent("message", { data: buffer }));
  stage.page.frames.tick();
}

function movePointer(place: { clientX: number; clientY: number }, pointerType = "mouse"): void {
  stage.page.surface.dispatchEvent(
    new PointerEvent("pointermove", { isPrimary: true, pointerType, ...place }),
  );
}

function showShape(id = 1, change: Partial<ShapeMessage> = {}, displayWidth = 800): void {
  tell(shapeMessage(id, change), { type: "cursor", mode: "shape", id, displayWidth });
}

test("asks the host to leave the cursor out of the video", async () => {
  await watch();
  expect(stage.host.lastRequest.video.cursor).toBe("local");
});

describe("while controlling", () => {
  test("hides the local cursor over the picture until the host sends one", async () => {
    await watch();
    const { style } = stage.page.surface;
    expect(style.cursor).toBe("");
    movePointer(PICTURE_CENTER);
    expect(style.cursor).toBe("none");
    movePointer(BLACK_BAR);
    expect(style.cursor).toBe("");
  });

  test("uses the shape as the local cursor over the picture", async () => {
    await watch();
    movePointer(PICTURE_CENTER);
    showShape();
    moveHostCursor(1);
    expect(stage.page.surface.style.cursor).toContain("data:image/png;base64,");
    expect(stage.page.surface.style.cursor).toEndWith("4 6, default");
    expect(overlayPosition()).toBeNull();
  });

  test("moves between the modes", async () => {
    await watch();
    movePointer(PICTURE_CENTER);
    showShape();
    moveHostCursor(1);
    const { style } = stage.page.surface;
    tell({ type: "cursor", mode: "hidden" });
    expect(style.cursor).toBe("none");
    tell({ type: "cursor", mode: "shape", id: 1, displayWidth: 800 });
    expect(style.cursor).toContain("image-set");
    tell({ type: "cursor", mode: "video" });
    expect(style.cursor).toBe("none");
    expect(overlayPosition()).toBeNull();
  });

  test("draws the host's cursor while the local pointer is elsewhere", async () => {
    await watch();
    showShape();
    moveHostCursor(1);
    expect(await until(overlayPosition, "the overlay")).toEqual({ x: 396, y: 294 });
    movePointer(PICTURE_CENTER);
    expect(overlayPosition()).toBeNull();
    movePointer(BLACK_BAR);
    expect(overlayPosition()).toEqual({ x: 396, y: 294 });
    expect(stage.page.surface.style.cursor).toBe("");
    movePointer(PICTURE_CENTER);
    stage.page.fire("surface", "pointerleave");
    expect(overlayPosition()).not.toBeNull();
  });

  test("draws the host's cursor while the pointer is locked", async () => {
    await watch();
    movePointer(PICTURE_CENTER);
    showShape();
    moveHostCursor(1);
    stage.page.setDocument("pointerLockElement", stage.page.surface);
    stage.page.fire("document", "pointerlockchange");
    expect(await until(overlayPosition, "the overlay")).toEqual({ x: 396, y: 294 });
    stage.page.setDocument("pointerLockElement", null);
    stage.page.fire("document", "pointerlockchange");
    expect(overlayPosition()).toBeNull();
  });

  test("draws the host's cursor for touch, which has none of its own", async () => {
    await watch();
    showShape();
    moveHostCursor(1);
    movePointer(PICTURE_CENTER, "touch");
    expect(await until(overlayPosition, "the overlay")).not.toBeNull();
  });
});

describe("while watching", () => {
  test("draws the shape where the host reports it and leaves the local cursor", async () => {
    await watch({ viewOnly: true });
    stage.page.surface.style.cursor = "help";
    movePointer(PICTURE_CENTER);
    showShape();
    expect(overlayPosition()).toBeNull();
    moveHostCursor(1, { x: 0, y: 0 });
    expect(await until(overlayPosition, "the overlay")).toEqual({ x: -4, y: 69 });
    moveHostCursor(2, { x: 65_535, y: 65_535 });
    expect(overlayPosition()).toEqual({ x: 796, y: 519 });
    expect(stage.page.surface.style.cursor).toBe("help");
  });

  test("shows nothing when the cursor is hidden or part of the video", async () => {
    await watch({ viewOnly: true });
    moveHostCursor(1);
    expect(overlayPosition()).toBeNull();
    showShape();
    await until(overlayPosition, "the overlay");
    for (const mode of ["hidden", "video"] as const) {
      tell({ type: "cursor", mode });
      expect(overlayPosition()).toBeNull();
      tell({ type: "cursor", mode: "shape", id: 1, displayWidth: 800 });
      expect(overlayPosition()).not.toBeNull();
    }
  });

  test("ignores positions that arrive late", async () => {
    await watch({ viewOnly: true });
    showShape();
    moveHostCursor(4_294_967_295);
    await until(overlayPosition, "the overlay");
    moveHostCursor(4_294_967_294, { x: 0, y: 0 });
    expect(overlayPosition()).toEqual({ x: 396, y: 294 });
    moveHostCursor(0, { x: 0, y: 0 });
    expect(overlayPosition()).toEqual({ x: -4, y: 69 });
  });

  test("does not catch clicks or take part in layout", async () => {
    await watch({ viewOnly: true });
    expect(overlay()?.style.pointerEvents).toBe("none");
    expect(overlay()?.style.position).toBe("fixed");
    expect(overlay()?.previousElementSibling).toBe(stage.page.video);
  });

  test("reports an unreadable image once and draws the next one", async () => {
    defineValue(globalThis, "createImageBitmap", () => Promise.reject(new Error("bad image")));
    const viewer = await watch({ viewOnly: true });
    showShape(1);
    for (let sequence = 1; sequence < 5; sequence += 1) moveHostCursor(sequence);
    await Bun.sleep(5);
    moveHostCursor(9);
    await Bun.sleep(5);
    expect(viewer.errors).toHaveLength(1);
    expect(overlayPosition()).toBeNull();
    defineValue(globalThis, "createImageBitmap", () => Promise.resolve({ width: 16, height: 20 }));
    showShape(2);
    expect(await until(overlayPosition, "the overlay")).not.toBeNull();
  });

  test("decodes each shape once", async () => {
    await watch({ viewOnly: true });
    showShape(1);
    moveHostCursor(1);
    await until(overlayPosition, "the overlay");
    showShape(2);
    await Bun.sleep(1);
    tell({ type: "cursor", mode: "shape", id: 1, displayWidth: 800 });
    await Bun.sleep(1);
    expect(decoded).toBe(2);
  });
});

test("remembers the last shapes and drops the oldest", () => {
  const state = new CursorState();
  const select = (id: number) => {
    state.receive({ type: "cursor", mode: "shape", id, displayWidth: 800 });
    return state.appearance.mode === "shape" && state.appearance.shape !== null;
  };
  for (let id = 0; id < MAX_CURSOR_SHAPES; id += 1) state.receive(shapeMessage(id));
  expect(select(0)).toBe(true);
  state.receive(shapeMessage(MAX_CURSOR_SHAPES));
  expect(select(0)).toBe(false);
  expect(select(1)).toBe(true);
  expect(select(MAX_CURSOR_SHAPES)).toBe(true);
});

describe("size", () => {
  const TOP_LEFT = { x: 0, y: 0 };
  const wide = { image: imageOfSize(400, 10) };

  test("scales with the picture, whatever the image's own size", async () => {
    await watch();
    movePointer(PICTURE_CENTER);
    showShape(1, {}, 1600);
    const { style } = stage.page.surface;
    expect(style.cursor).toContain(" 4.0000x) 2 3, default");
    showShape(2, {}, 400);
    expect(style.cursor).toContain(" 1.0000x) 8 12, default");
    showShape(3, { image: imageOfSize(16, 20) }, 1600);
    expect(style.cursor).toContain(" 2.0000x) 2 3, default");
  });

  test("draws the overlay at the size from the message", async () => {
    await watch({ viewOnly: true });
    showShape(1, wide, 1600);
    moveHostCursor(1);
    expect(await until(overlayPosition, "the overlay")).toEqual({ x: 398, y: 297 });
    expect(overlay()?.style).toMatchObject({ width: "16px", height: "20px" });
    expect(overlay()?.style.transform).toEndWith("scale(0.5)");
    expect(overlayClip()).toEqual([0, 0, 0, 0]);
  });

  test("clips the overlay to the picture", async () => {
    await watch({ viewOnly: true });
    showShape(1, {}, 400);
    moveHostCursor(1, TOP_LEFT);
    await until(overlayPosition, "the overlay");
    expect(overlayClip()).toEqual([6, 0, 0, 4]);
    moveHostCursor(2, { x: 65_535, y: 65_535 });
    expect(overlayClip()).toEqual([0, 12, 14, 0]);
  });

  test("clips the overlay to an ancestor that hides part of the video", async () => {
    const { surface } = stage.page;
    surface.style.overflow = "hidden";
    const rect = { left: 0, top: 0, width: 402, height: 600 };
    defineValue(surface, "getBoundingClientRect", () => rect);
    await watch({ viewOnly: true });
    showShape();
    moveHostCursor(1);
    await until(overlayPosition, "the overlay");
    expect(overlayClip().map(Math.round)).toEqual([0, 10, 0, 0]);
  });

  const undrawable = [
    ["an image with other proportions", PICTURE_CENTER, wide, 800],
    ["a shape larger than browsers accept", PICTURE_CENTER, {}, 80],
    ["a shape that would leave the picture", { clientX: 795, clientY: 300 }, {}, 800],
  ] as const;
  for (const [name, place, change, displayWidth] of undrawable) {
    test(`draws ${name} at the local pointer itself`, async () => {
      await watch();
      movePointer(place);
      showShape(1, change, displayWidth);
      const scale = 800 / displayWidth;
      expect(await until(overlayPosition, "the overlay")).toEqual({
        x: place.clientX - 4 * scale,
        y: place.clientY - 6 * scale,
      });
      expect(stage.page.surface.style.cursor).toBe("none");
      movePointer({ ...place, clientY: 310 });
      stage.page.frames.tick();
      expect(overlayPosition()?.y).toBe(310 - 6 * scale);
    });
  }

  test("goes back to the local cursor once the shape fits again", async () => {
    await watch();
    movePointer({ clientX: 795, clientY: 300 });
    showShape();
    await until(overlayPosition, "the overlay");
    movePointer(PICTURE_CENTER);
    stage.page.frames.tick();
    expect(overlayPosition()).toBeNull();
    expect(stage.page.surface.style.cursor).toContain("image-set");
  });
});

describe("cleanup", () => {
  test("forgets the cursor on a reconnect", async () => {
    const viewer = await watch();
    movePointer(PICTURE_CENTER);
    showShape();
    moveHostCursor(50);
    const { host } = stage;
    const ready = Promise.withResolvers<undefined>();
    host.handle = async (request, socket) => {
      await ready.promise;
      await host.offer(request, socket);
    };
    host.peer.become("failed");
    await until(() => host.requests.length === 2, "the retry");
    expect(document.querySelectorAll("canvas")).toHaveLength(0);
    expect(stage.page.surface.style.cursor).toBe("");
    ready.resolve(undefined);
    await viewer.reaches("connected");
    movePointer(PICTURE_CENTER);
    expect(stage.page.surface.style.cursor).toBe("none");
    tell({ type: "cursor", mode: "shape", id: 1, displayWidth: 800 });
    expect(stage.page.surface.style.cursor).toBe("default");
    movePointer(BLACK_BAR);
    showShape(2);
    expect(overlayPosition()).toBeNull();
    moveHostCursor(1);
    expect(await until(overlayPosition, "the overlay")).not.toBeNull();
  });

  test("removes the overlay and restores the page's own cursor on close", async () => {
    stage.page.surface.style.cursor = "crosshair";
    const viewer = await watch();
    movePointer(PICTURE_CENTER);
    showShape();
    expect(overlay()).not.toBeNull();
    viewer.session.close();
    expect(overlay()).toBeNull();
    expect(stage.page.surface.style.cursor).toBe("crosshair");
    movePointer(PICTURE_CENTER);
    expect(stage.page.surface.style.cursor).toBe("crosshair");
  });
});
