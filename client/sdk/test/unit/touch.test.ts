import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import type { ControlFromViewer } from "@opendesk/protocol";
import { InputStage } from "./support/input-stage.ts";
import { sizeVideo } from "./support/page.ts";

let stage: InputStage;
beforeEach(() => {
  jest.useFakeTimers();
  stage = new InputStage();
  stage.start();
});
afterEach(() => {
  stage.stop();
  jest.useRealTimers();
});

const MIDDLE = { x: 32_768, y: 32_768 };
const click = (button: number, at: { x: number; y: number }): ControlFromViewer[] => [
  { type: "button", button, down: true, ...at },
  { type: "button", button, down: false, ...at },
];

function pinch(from: number, to: number): void {
  stage.touch("pointerdown", 400 - from, 300, 1);
  stage.touch("pointerdown", 400 + from, 300, 2);
  stage.touch("pointermove", 400 - to, 300, 1);
  stage.touch("pointermove", 400 + to, 300, 2);
  stage.touch("pointerup", 400 - to, 300, 1);
  stage.touch("pointermove", 100, 100, 2);
  stage.touch("pointerup", 100, 100, 2);
}

function pictureTransform(): string {
  return stage.page.video.style.transform;
}

describe("one finger", () => {
  test("a tap clicks where it started", () => {
    stage.touch("pointerdown", 400, 300);
    expect(stage.control).toEqual([]);
    stage.touch("pointermove", 404, 303);
    stage.touch("pointerup", 404, 303);
    expect(stage.control).toEqual(click(0, MIDDLE));
  });

  test("a quick second tap nearby lands on the same spot", () => {
    stage.tap(400, 300, 1000);
    stage.tap(412, 308, 1200);
    expect(stage.takeControl()).toEqual([...click(0, MIDDLE), ...click(0, MIDDLE)]);
    stage.tap(420, 300, 3000);
    expect(stage.takeControl()).not.toEqual(click(0, MIDDLE));
  });

  test("holding still right-clicks on release", () => {
    stage.touch("pointerdown", 400, 300);
    jest.advanceTimersByTime(500);
    expect(stage.control).toEqual([]);
    stage.touch("pointerup", 400, 300);
    expect(stage.control).toEqual(click(2, MIDDLE));
  });

  test("holding and then moving drags", () => {
    stage.touch("pointerdown", 400, 300);
    jest.advanceTimersByTime(500);
    stage.touch("pointermove", 600, 300);
    stage.touch("pointerup", 600, 300);
    expect(stage.control).toEqual([
      { type: "button", button: 0, down: true, ...MIDDLE },
      { type: "button", button: 0, down: false, x: 49_151, y: 32_768 },
    ]);
    expect(stage.packets.at(-1)).toMatchObject({ kind: "absolute", x: 49_151 });
  });

  test("a swipe scrolls what is under it, at the speed of the finger", () => {
    stage.hostWidth = 1600;
    stage.touch("pointerdown", 400, 300);
    stage.touch("pointermove", 400, 270);
    stage.touch("pointermove", 410, 250);
    expect(stage.control).toEqual([
      { type: "wheel", dx: 0, dy: 60 },
      { type: "wheel", dx: -20, dy: 40 },
    ]);
    expect(stage.packets[0]).toMatchObject({ kind: "absolute", ...MIDDLE });
  });

  test("a flick keeps scrolling and slows down until a tap stops it without clicking", () => {
    stage.hostWidth = 800;
    stage.touch("pointerdown", 400, 300, 1, 1000);
    stage.touch("pointermove", 400, 250, 1, 1020);
    stage.touch("pointermove", 400, 200, 1, 1040);
    stage.touch("pointerup", 400, 200, 1, 1050);
    stage.takeControl();
    stage.page.frames.tick(1066);
    stage.page.frames.tick(1082);
    const [first, second] = stage.takeControl();
    if (first?.type !== "wheel" || second?.type !== "wheel") throw new Error("no glide");
    expect(first.dy).toBeGreaterThan(second.dy);
    expect(second.dy).toBeGreaterThan(0);
    stage.tap(400, 300, 1090);
    stage.page.frames.tick(1100);
    expect(stage.control).toEqual([]);
  });

  test("a glide comes to rest by itself", () => {
    stage.touch("pointerdown", 400, 300, 1, 1000);
    stage.touch("pointermove", 400, 200, 1, 1040);
    stage.touch("pointerup", 400, 200, 1, 1050);
    let now = 1050;
    while (stage.page.frames.waiting > 0 && now < 10_000) stage.page.frames.tick((now += 16));
    expect(now).toBeLessThan(4000);
  });

  test("a mouse stops a glide", () => {
    stage.touch("pointerdown", 400, 300, 1, 1000);
    stage.touch("pointermove", 400, 200, 1, 1040);
    stage.touch("pointerup", 400, 200, 1, 1050);
    stage.pointer("pointermove", { clientX: 100, clientY: 200 });
    stage.takeControl();
    stage.page.frames.tick(1066);
    expect(stage.control).toEqual([]);
  });

  test("losing the window drops what was being dragged", () => {
    stage.touch("pointerdown", 400, 300);
    jest.advanceTimersByTime(500);
    stage.touch("pointermove", 600, 300);
    stage.takeControl();
    stage.page.fire("window", "blur");
    expect(stage.takeControl()).toEqual([
      { type: "button", button: 0, down: false, x: 49_151, y: 32_768 },
    ]);
    stage.tap(400, 300);
    expect(stage.takeControl()).toEqual(click(0, MIDDLE));
  });
});

describe("two fingers", () => {
  test("zoom the picture and send nothing", () => {
    pinch(50, 100);
    expect(pictureTransform()).toBe("translate(-400px, -300px) scale(2)");
    expect(stage.page.video.style.clipPath).toBe("inset(150px 200px 150px 200px)");
    expect(stage.control).toEqual([]);
    expect(stage.packets).toEqual([]);
  });

  test("never zoom out past the whole picture", () => {
    pinch(100, 20);
    expect(pictureTransform()).toBe("");
  });

  test("keep the picture inside its frame", () => {
    pinch(50, 100);
    stage.touch("pointerdown", 200, 300, 1);
    stage.touch("pointerdown", 400, 300, 2);
    stage.touch("pointermove", 900, 300, 1);
    stage.touch("pointermove", 1100, 300, 2);
    expect(pictureTransform()).toBe("translate(0px, -300px) scale(2)");
  });

  test("clip what is around the picture only while it is zoomed", () => {
    const { style } = stage.page.surface;
    pinch(50, 100);
    expect(style.overflow).toBe("clip");
    pinch(100, 20);
    expect(style.overflow).toBe("");
  });

  test("give the picture its own style back at the end", () => {
    stage.stop();
    stage = new InputStage();
    const { style } = stage.page.video;
    style.transformOrigin = "left";
    stage.start();
    pinch(50, 100);
    expect(style.transformOrigin).toBe("0 0");
    stage.dispose();
    expect([style.transform, style.transformOrigin, style.clipPath]).toEqual(["", "left", ""]);
  });

  test("Fill keeps the painted picture under the fingers and ignores cropped taps", () => {
    const { video } = stage.page;
    sizeVideo(video, { width: 360, height: 800 }, { width: 1920, height: 1080 });
    video.style.objectFit = "cover";
    stage.zoom?.pinch(
      [
        { x: 30, y: 300 },
        { x: 90, y: 300 },
      ],
      [
        { x: 170, y: 300 },
        { x: 290, y: 300 },
      ],
    );
    expect(pictureTransform()).toBe("translate(0px, -300px) scale(2)");
    stage.tap(-20, 300);
    expect(stage.takeControl()).toEqual([]);
    stage.tap(50, 300, 1500);
    expect(stage.takeControl()).toEqual(click(0, { x: 25625, y: 24576 }));
  });

  test("a tap after zooming lands on what is under the finger", () => {
    pinch(50, 100);
    stage.tap(600, 300);
    expect(stage.takeControl()).toEqual(click(0, { x: 40_959, y: 32_768 }));
  });
});
