import { afterEach, beforeEach, expect, test } from "bun:test";
import { GamepadFinder } from "../../src/gamepad/gamepad-finder.ts";
import { NEUTRAL, readState } from "../../src/gamepad/gamepad-state.ts";
import { fakeGamepad } from "../fake-gamepad.ts";
import { plugIn } from "./support/gamepads.ts";
import { defineValue, openPage, type Page } from "./support/page.ts";

let page: Page;
beforeEach(() => {
  page = openPage();
});
afterEach(() => page.restore());

test("a resting controller is neutral", () => {
  expect(readState(fakeGamepad())).toEqual(NEUTRAL);
  expect(readState({ buttons: [], axes: [] })).toEqual(NEUTRAL);
});

test("every button keeps its number, except the triggers", () => {
  for (let index = 0; index < 18; index++) {
    const { buttons } = readState(fakeGamepad({ down: [index], triggers: [1, 1] }));
    expect(buttons).toBe(index === 6 || index === 7 ? 0 : 1 << index);
  }
});

test("values the browser should never send stay inside the protocol's limits", () => {
  const wild = fakeGamepad({ triggers: [7, Number.NaN], axes: [-9, 9, Number.NaN, -0.00001] });
  const extra = Array.from({ length: 40 }, () => ({ pressed: true, touched: true, value: 1 }));
  expect(readState(wild)).toEqual({
    ...NEUTRAL,
    leftTrigger: 255,
    leftX: -32_767,
    leftY: 32_767,
  });
  expect(readState({ buttons: extra, axes: [] }).buttons).toBe(0x3ff3f);
});

test("keeps the same controller while it stays connected", () => {
  const finder = new GamepadFinder();
  const second = fakeGamepad({}, { index: 1 });
  plugIn(null, second);
  expect(finder.find().gamepad).toBe(second);
  plugIn(fakeGamepad(), second);
  expect(finder.find().gamepad).toBe(second);
  plugIn(fakeGamepad(), fakeGamepad({}, { index: 1, connected: false }));
  expect(finder.find().gamepad?.index).toBe(0);
});

test("tells apart no controller, an unknown one and no permission", () => {
  const finder = new GamepadFinder();
  plugIn(null, null);
  expect(finder.find().status).toBe("missing");
  plugIn(fakeGamepad({}, { mapping: "" }));
  expect(finder.find().status).toBe("unrecognized");
  defineValue(navigator, "getGamepads", () => {
    throw new DOMException("not allowed", "SecurityError");
  });
  expect(finder.find().status).toBe("blocked");
  defineValue(navigator, "getGamepads", undefined);
  expect(finder.find().status).toBe("blocked");
});
