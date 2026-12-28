import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { textMessages } from "../../src/input/typed-text.ts";
import { InputStage } from "./support/input-stage.ts";
import { defineValue } from "./support/page.ts";

let stage: InputStage;
beforeEach(() => {
  stage = new InputStage();
  stage.start();
  stage.keyboard.open();
});
afterEach(() => stage.stop());

function field(): HTMLTextAreaElement {
  const element = stage.page.surface.querySelector("textarea");
  if (!element) throw new Error("the keyboard has no field");
  return element;
}

function edit(change: (value: string) => string, isComposing = false): void {
  field().value = change(field().value);
  const event = new stage.page.window.InputEvent("input", { bubbles: true, isComposing });
  field().dispatchEvent(event as unknown as Event);
}

const write = (text: string) => edit((value) => value + text);
const erase = (count = 1) => edit((value) => value.slice(0, -count));

function keydown(key: string, init: KeyboardEventInit = {}): Event {
  const event = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...init });
  field().dispatchEvent(event);
  return event;
}

function sent(): string[] {
  return stage.takeControl().map((message) => {
    if (message.type === "text") return `"${message.text}"`;
    if (message.type === "key") return `${message.down ? "+" : "-"}${message.code}`;
    return message.type;
  });
}

const press = (code: string) => [`+${code}`, `-${code}`];

describe("typing", () => {
  test("sends what the keyboard inserts", () => {
    write("h");
    write("ey 👋🏽");
    expect(sent()).toEqual(['"h"', '"ey 👋🏽"']);
  });

  test("sends a space, a new line and backspace as keys", () => {
    write(" ");
    write("a\nb");
    erase();
    expect(sent()).toEqual([
      ...press("Space"),
      '"a"',
      ...press("Enter"),
      '"b"',
      ...press("Backspace"),
    ]);
  });

  test("backspace works before anything was typed, however often", () => {
    for (let count = 0; count < 80; count += 1) erase();
    expect(sent().filter((key) => key === "+Backspace")).toHaveLength(80);
  });

  test("replays a word the keyboard corrects while composing", () => {
    edit((value) => `${value}teh`, true);
    edit((value) => `${value.slice(0, -2)}he`, true);
    expect(sent()).toEqual(['"teh"', ...press("Backspace"), ...press("Backspace"), '"he"']);
  });

  test("removes an emoji with one backspace", () => {
    write("👨‍👩‍👧");
    erase("👨‍👩‍👧".length);
    expect(sent()).toEqual(['"👨‍👩‍👧"', ...press("Backspace")]);
  });

  test("starts a new word after a tap on the picture, and stays open", () => {
    write("cat");
    stage.tap(400, 300);
    expect(document.activeElement).toBe(field());
    expect(field().value.trim()).toBe("");
    sent();
    write("s");
    expect(sent()).toEqual(['"s"']);
  });

  test("splits long text and drops control characters", () => {
    expect(textMessages(`${"a".repeat(255)}👋\u0007b`)).toEqual(["a".repeat(255), "👋b"]);
  });
});

describe("keys", () => {
  test("named keys go through and stay out of the page", () => {
    const seen: string[] = [];
    document.addEventListener("keydown", ({ key }) => seen.push(key));
    expect(keydown("Tab").defaultPrevented).toBe(true);
    expect(keydown("a").defaultPrevented).toBe(false);
    expect(sent()).toEqual(press("Tab"));
    expect(seen).toEqual([]);
  });

  test("a modifier applies to the next key only", () => {
    stage.keyboard.toggleModifier("MetaLeft");
    expect(stage.keyboardStates.at(-1)).toEqual({ open: true, modifiers: ["MetaLeft"] });
    write("c");
    write("c");
    expect(sent()).toEqual(["+MetaLeft", ...press("KeyC"), "-MetaLeft", '"c"']);
    expect(stage.keyboardStates.at(-1)).toEqual({ open: true, modifiers: [] });
  });

  test("a modifier is spent by a whole word too", () => {
    stage.keyboard.toggleModifier("MetaLeft");
    write("hello");
    write("q");
    expect(sent()).toEqual(['"hello"', '"q"']);
    expect(stage.keyboardStates.at(-1)).toEqual({ open: true, modifiers: [] });
  });

  test("modifiers combine, also with keys that report themselves", () => {
    stage.keyboard.toggleModifier("MetaLeft");
    stage.keyboard.toggleModifier("AltLeft");
    stage.keyboard.toggleModifier("AltLeft");
    expect(keydown("?").defaultPrevented).toBe(true);
    stage.keyboard.toggleModifier("AltLeft");
    stage.keyboard.press("ArrowLeft");
    expect(sent()).toEqual([
      "+MetaLeft",
      "+ShiftLeft",
      ...press("Slash"),
      "-ShiftLeft",
      "-MetaLeft",
      "+AltLeft",
      ...press("ArrowLeft"),
      "-AltLeft",
    ]);
  });

  test("shortcuts from a real keyboard keep working", () => {
    keydown("v", { metaKey: true });
    keydown("ArrowLeft", { altKey: true });
    keydown("Backspace", { altKey: true });
    expect(keydown("å", { altKey: true }).defaultPrevented).toBe(false);
    expect(sent()).toEqual([
      "+MetaLeft",
      ...press("KeyV"),
      "-MetaLeft",
      "+AltLeft",
      ...press("ArrowLeft"),
      "-AltLeft",
      "+AltLeft",
      ...press("Backspace"),
      "-AltLeft",
    ]);
  });
});

test("closes when the phone hides its keyboard, but not when it is turned", () => {
  stage.stop();
  stage = new InputStage();
  const viewport = Object.assign(new EventTarget(), { width: 390, height: 760 });
  defineValue(stage.page.window, "visualViewport", viewport);
  const resize = (width: number, height: number) => {
    Object.assign(viewport, { width, height });
    viewport.dispatchEvent(new Event("resize"));
  };
  stage.start();
  stage.keyboard.open();
  resize(390, 420);
  resize(390, 460);
  resize(844, 180);
  resize(390, 420);
  expect(stage.keyboard.isOpen).toBe(true);
  resize(390, 760);
  expect(stage.keyboard.isOpen).toBe(false);
});

test("reports when it opens and closes, and cleans up", () => {
  stage.keyboard.close();
  expect(stage.keyboardStates).toEqual([
    { open: true, modifiers: [] },
    { open: false, modifiers: [] },
  ]);
  stage.dispose();
  expect(stage.page.surface.querySelector("textarea")).toBeNull();
});

test("disposing lets go of a modifier that was armed while the keyboard was closed", () => {
  stage.keyboard.close();
  stage.keyboard.toggleModifier("MetaLeft");
  stage.dispose();
  expect(stage.keyboardStates.slice(-2)).toEqual([
    { open: false, modifiers: ["MetaLeft"] },
    { open: false, modifiers: [] },
  ]);
});
