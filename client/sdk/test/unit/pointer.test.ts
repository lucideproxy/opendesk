import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { InputStage } from "./support/input-stage.ts";
import { defineValue, sizeVideo } from "./support/page.ts";

let stage: InputStage;
beforeEach(() => {
  stage = new InputStage();
  stage.start();
});
afterEach(() => stage.stop());

const FULL_HD = { width: 1920, height: 1080 };

describe("absolute movement", () => {
  const cases = [
    { name: "top left of the picture", at: [0, 75], x: 0, y: 0 },
    { name: "bottom right of the picture", at: [800, 525], x: 65_535, y: 65_535 },
    { name: "middle", at: [400, 300], x: 32_768, y: 32_768 },
    { name: "a quarter in", at: [200, 187.5], x: 16_384, y: 16_384 },
    { name: "the black bar above", at: [400, 10], x: 32_768, y: 0 },
    { name: "the black bar below", at: [400, 599], x: 32_768, y: 65_535 },
  ] as const;
  for (const { name, at, x, y } of cases) {
    test(`maps ${name} in a letterboxed video`, () => {
      stage.pointer("pointermove", { clientX: at[0], clientY: at[1] });
      expect(stage.packets).toEqual([{ kind: "absolute", sequence: 1, x, y }]);
    });
  }

  test("maps a pillarboxed video", () => {
    sizeVideo(stage.page.video, { width: 1000, height: 300 }, { width: 400, height: 300 });
    stage.pointer("pointermove", { clientX: 300, clientY: 0 });
    stage.page.frames.tick();
    stage.pointer("pointermove", { clientX: 700, clientY: 300 });
    expect(stage.packets).toMatchObject([
      { x: 0, y: 0 },
      { x: 65_535, y: 65_535 },
    ]);
  });

  test("leaves borders and padding out of the picture", () => {
    sizeVideo(stage.page.video, { width: 1020, height: 620 }, { width: 1000, height: 600 });
    stage.page.video.style.border = "4px solid black";
    stage.page.video.style.padding = "6px";
    stage.pointer("pointermove", { clientX: 10, clientY: 10 });
    stage.page.frames.tick();
    stage.pointer("pointermove", { clientX: 510, clientY: 310 });
    expect(stage.packets).toMatchObject([
      { x: 0, y: 0 },
      { x: 32_768, y: 32_768 },
    ]);
  });

  test("follows object-fit", () => {
    sizeVideo(stage.page.video, { width: 800, height: 600 }, FULL_HD);
    stage.page.video.style.objectFit = "fill";
    stage.pointer("pointermove", { clientX: 0, clientY: 0 });
    stage.page.frames.tick();
    stage.page.video.style.objectFit = "cover";
    stage.pointer("pointermove", { clientX: 0, clientY: 0 });
    expect(stage.packets).toMatchObject([
      { x: 0, y: 0 },
      { x: 8192, y: 0 },
    ]);
  });

  for (const objectFit of ["none", "scale-down"]) {
    test(`leaves a small picture at its own size with object-fit: ${objectFit}`, () => {
      sizeVideo(stage.page.video, FULL_HD, { width: 1280, height: 720 });
      stage.page.video.style.objectFit = objectFit;
      stage.pointer("pointermove", { clientX: 320, clientY: 180 });
      stage.page.frames.tick();
      stage.pointer("pointermove", { clientX: 1600, clientY: 900 });
      expect(stage.packets).toMatchObject([
        { x: 0, y: 0 },
        { x: 65_535, y: 65_535 },
      ]);
    });
  }

  test("fits or crops a large picture as object-fit says", () => {
    sizeVideo(stage.page.video, { width: 960, height: 540 }, FULL_HD);
    stage.page.video.style.objectFit = "scale-down";
    stage.pointer("pointermove", { clientX: 0, clientY: 0 });
    stage.page.frames.tick();
    stage.page.video.style.objectFit = "none";
    stage.pointer("pointermove", { clientX: 0, clientY: 0 });
    expect(stage.packets).toMatchObject([
      { x: 0, y: 0 },
      { x: 16_384, y: 16_384 },
    ]);
  });

  const positions = [
    ["", 75],
    ["50% 0%", 0],
    ["0% 100%", 150],
    ["50% 20px", 20],
    ["50% calc(100% - 30px)", 120],
    ["0px calc(-30px + 100%)", 120],
  ] as const;
  for (const [objectPosition, top] of positions) {
    test(`follows object-position "${objectPosition}"`, () => {
      stage.page.video.style.objectPosition = objectPosition;
      stage.pointer("pointermove", { clientX: 400, clientY: top });
      stage.page.frames.tick();
      stage.pointer("pointermove", { clientX: 400, clientY: top + 225 });
      expect(stage.packets).toMatchObject([
        { x: 32_768, y: 0 },
        { x: 32_768, y: 32_768 },
      ]);
    });
  }

  test("sends nothing before the picture size is known", () => {
    sizeVideo(stage.page.video, { width: 800, height: 600 }, { width: 0, height: 0 });
    stage.pointer("pointermove", { clientX: 10, clientY: 10 });
    expect(stage.packets).toEqual([]);
  });

  test("sends at once when idle and the latest position once per frame after that", () => {
    const { frames } = stage.page;
    stage.pointer("pointermove", { clientX: 100, clientY: 300 });
    expect(stage.packets).toHaveLength(1);
    stage.pointer("pointermove", { clientX: 200, clientY: 300 });
    stage.pointer("pointermove", { clientX: 400, clientY: 300 });
    expect(stage.packets).toHaveLength(1);
    frames.tick();
    expect(stage.packets).toHaveLength(2);
    expect(stage.packets[1]).toMatchObject({ sequence: 2, x: 32_768 });
    frames.tick();
    expect(stage.packets).toHaveLength(2);
    expect(frames.waiting).toBe(0);
    stage.pointer("pointermove", { clientX: 800, clientY: 300 });
    expect(stage.packets).toHaveLength(3);
  });

  test("ignores a second finger", () => {
    stage.pointer("pointerdown", { clientX: 400, clientY: 300, buttons: 1, isPrimary: false });
    stage.pointer("pointermove", { clientX: 500, clientY: 300, buttons: 1, isPrimary: false });
    expect(stage.packets).toEqual([]);
    expect(stage.control).toEqual([]);
  });
});

describe("buttons", () => {
  const middle = { clientX: 400, clientY: 300 };
  const position = { x: 32_768, y: 32_768 };

  test("carry the position they happened at", () => {
    stage.pointer("pointerdown", { ...middle, buttons: 1 });
    stage.pointer("pointerup", { ...middle, buttons: 0 });
    expect(stage.control).toEqual([
      { type: "button", button: 0, down: true, ...position },
      { type: "button", button: 0, down: false, ...position },
    ]);
  });

  test("are told apart when pressed together", () => {
    stage.pointer("pointerdown", { ...middle, buttons: 1 });
    stage.pointer("pointermove", { ...middle, buttons: 1 | 2 });
    stage.pointer("pointermove", { ...middle, buttons: 2 | 4 });
    stage.pointer("pointermove", { ...middle, buttons: 4 | 8 | 16 });
    stage.pointer("pointerup", { ...middle, buttons: 0 });
    const presses = stage.control.map((message) =>
      message.type === "button" ? [message.button, message.down] : [],
    );
    expect(presses).toEqual([
      [0, true],
      [2, true],
      [0, false],
      [1, true],
      [2, false],
      [3, true],
      [4, true],
      [1, false],
      [3, false],
      [4, false],
    ]);
  });

  test("pressed on a black bar do nothing, even after moving onto the picture", () => {
    stage.pointer("pointerdown", { clientX: 400, clientY: 10, buttons: 1 });
    stage.pointer("pointermove", { ...middle, buttons: 1 });
    stage.pointer("pointerup", { ...middle, buttons: 0 });
    expect(stage.control).toEqual([]);
  });

  test("released outside the picture are still released", () => {
    stage.pointer("pointerdown", { ...middle, buttons: 1 });
    stage.pointer("pointerup", { clientX: 400, clientY: -50, buttons: 0 });
    expect(stage.control.at(-1)).toEqual({
      type: "button",
      button: 0,
      down: false,
      x: 32_768,
      y: 0,
    });
  });

  test("send the pending position first", () => {
    stage.pointer("pointermove", { clientX: 100, clientY: 300 });
    stage.pointer("pointermove", middle);
    stage.pointer("pointerdown", { ...middle, buttons: 1 });
    expect(stage.packets.at(-1)).toMatchObject(position);
    stage.page.frames.tick();
    expect(stage.packets).toHaveLength(2);
  });

  test("focus the surface and keep the browser's own actions away", () => {
    let focused = 0;
    stage.page.surface.focus = () => {
      focused += 1;
    };
    stage.pointer("pointerdown", { ...middle, buttons: 1 });
    expect(focused).toBe(1);
    for (const type of ["mousedown", "mouseup", "auxclick", "contextmenu", "dragstart"]) {
      expect(stage.pointer(type).defaultPrevented).toBe(true);
    }
  });
});

describe("pointer lock", () => {
  beforeEach(() => stage.page.setDocument("pointerLockElement", stage.page.surface));

  test("sends running totals so a lost packet loses no movement", () => {
    stage.pointer("pointermove", { movementX: 5, movementY: -3 });
    stage.pointer("pointermove", { movementX: 10, movementY: 1 });
    stage.pointer("pointermove", { movementX: -20, movementY: 1 });
    stage.page.frames.tick();
    expect(stage.packets).toEqual([
      { kind: "relative", sequence: 1, totalX: 5, totalY: -3 },
      { kind: "relative", sequence: 2, totalX: -5, totalY: -1 },
    ]);
  });

  test("keeps fractions of a pixel", () => {
    for (let step = 0; step < 4; step += 1) {
      stage.pointer("pointermove", { movementX: 0.25 });
      stage.page.frames.tick();
    }
    expect(stage.packets.at(-1)).toMatchObject({ totalX: 1 });
  });

  test("sends buttons without a position, after the movement before them", () => {
    stage.pointer("pointermove", { movementX: 1 });
    stage.pointer("pointermove", { movementX: 1 });
    stage.pointer("pointerdown", { buttons: 1 });
    expect(stage.packets.at(-1)).toMatchObject({ totalX: 2 });
    expect(stage.control).toEqual([{ type: "button", button: 0, down: true }]);
  });

  test("returns to positions when the lock ends", () => {
    stage.pointer("pointermove", { movementX: 7 });
    stage.page.frames.tick();
    stage.page.setDocument("pointerLockElement", null);
    stage.pointer("pointermove", { clientX: 400, clientY: 300 });
    stage.page.frames.tick();
    stage.page.setDocument("pointerLockElement", stage.page.surface);
    stage.pointer("pointermove", { movementX: 1 });
    expect(stage.packets).toMatchObject([
      { kind: "relative", totalX: 7 },
      { kind: "absolute", x: 32_768 },
      { kind: "relative", totalX: 8 },
    ]);
  });
});

describe("a button held while the pointer is taken away", () => {
  const up = { type: "button" as const, button: 2, down: false };

  test("is released once when the lock ends", () => {
    stage.page.setDocument("pointerLockElement", stage.page.surface);
    stage.key("keydown", "KeyW");
    stage.pointer("pointerdown", { buttons: 2 });
    stage.page.fire("document", "pointerlockchange");
    stage.takeControl();
    stage.page.setDocument("pointerLockElement", null);
    stage.page.fire("document", "pointerlockchange");
    stage.pointer("pointerup", { buttons: 0 });
    expect(stage.takeControl()).toEqual([up]);
  });

  test("is released when the capture is lost, unless a lock took over", () => {
    stage.pointer("pointerdown", { clientX: 400, clientY: 300, buttons: 2 });
    stage.takeControl();
    stage.page.setDocument("pointerLockElement", stage.page.surface);
    stage.page.fire("surface", "lostpointercapture");
    expect(stage.takeControl()).toEqual([]);
    stage.page.setDocument("pointerLockElement", null);
    stage.page.fire("surface", "lostpointercapture");
    expect(stage.takeControl()).toEqual([up]);
  });
});

test("moves relatively while locked inside a shadow root", () => {
  const { root, host } = stage.moveToShadow();
  stage.page.setDocument("pointerLockElement", host);
  defineValue(root, "pointerLockElement", stage.page.surface);
  defineValue(stage.page.surface, "setPointerCapture", () => {
    throw new Error("a locked pointer cannot be captured");
  });
  stage.pointer("pointermove", { movementX: 5 });
  stage.pointer("pointerdown", { buttons: 1 });
  expect(stage.packets[0]).toMatchObject({ kind: "relative", totalX: 5 });
  expect(stage.control).toEqual([{ type: "button", button: 0, down: true }]);
});

describe("wheel", () => {
  test("turns lines and pages into pixels", () => {
    expect(stage.wheel(0, 3, -120.5).defaultPrevented).toBe(true);
    stage.wheel(1, -1, 3);
    stage.wheel(2, 1, -1);
    stage.wheel(0, 0, 0);
    expect(stage.control).toEqual([
      { type: "wheel", dx: 3, dy: -120.5 },
      { type: "wheel", dx: -16, dy: 48 },
      { type: "wheel", dx: 800, dy: -600 },
    ]);
  });

  test("keeps a trackpad pinch from scrolling", () => {
    expect(stage.wheel(0, 0, 4, { ctrlKey: true }).defaultPrevented).toBe(true);
    expect(stage.control).toEqual([]);
  });

  test("scrolls while a real Control or AltGr key is held", () => {
    for (const code of ["ControlLeft", "ControlRight"]) {
      stage.key("keydown", code);
      stage.wheel(0, 0, 4, { ctrlKey: true });
      stage.key("keyup", code);
    }
    stage.key("keydown", "AltRight", { key: "AltGraph", isAltGraph: true });
    stage.wheel(0, 0, 4, { ctrlKey: true, altKey: true });
    const scroll = { type: "wheel" as const, dx: 0, dy: 4 };
    const scrolled = stage.control.filter(({ type }) => type === "wheel");
    expect(scrolled).toEqual([scroll, scroll, scroll]);
  });
});
