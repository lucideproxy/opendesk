import type { CDPSession, Page } from "@playwright/test";
import type { ControlFromViewer } from "@dididesk/protocol";
import type { ModifierKey } from "../../src/index.ts";
import { inputOnly } from "../input-messages.ts";
import { Fingers, type Spot } from "./fingers.ts";
import { type Desk, expect, test as base } from "./harness.ts";

type Box = Spot & { width: number; height: number };

const PHONE = { width: 400, height: 800 };
const FRAME: Box = { x: 0, y: 40, width: 400, height: 425 };
const PICTURE: Box = { x: 0, y: 140, width: 400, height: 225 };
const MIDDLE: Spot = { x: 200, y: 252.5 };
const LAST = 65_535;

const test = base.extend<{ fingers: Fingers; ime: CDPSession }>({
  fingers: async ({ desk }, use) => {
    await desk.start();
    await desk.plays();
    await use(await Fingers.on(desk.page));
    expect(await browserView(desk.page)).toEqual({ scrolled: 0, zoom: 1 });
    const { violations, errors } = await desk.read();
    expect({ violations, errors }).toEqual({ violations: [], errors: [] });
  },
  ime: async ({ page }, use) => {
    await use(await page.context().newCDPSession(page));
  },
});

test.use({ viewport: PHONE, hasTouch: true, isMobile: true });

function onHost({ x, y }: Spot, picture = PICTURE): Spot {
  return {
    x: Math.round(((x - picture.x) / picture.width) * LAST),
    y: Math.round(((y - picture.y) / picture.height) * LAST),
  };
}

function press(button: number, at: Spot): ControlFromViewer {
  return { type: "button", button, down: true, ...onHost(at) };
}

function release(button: number, at: Spot): ControlFromViewer {
  return { type: "button", button, down: false, ...onHost(at) };
}

function click(button: number, at: Spot): ControlFromViewer[] {
  return [press(button, at), release(button, at)];
}

const stroke = (code: string) => [`+${code}`, `-${code}`];

async function input(desk: Desk): Promise<ControlFromViewer[]> {
  return inputOnly((await desk.read()).control);
}

async function typed(desk: Desk): Promise<string[]> {
  return (await input(desk)).map((message) => {
    if (message.type === "text") return `"${message.text}"`;
    if (message.type === "key") return `${message.down ? "+" : "-"}${message.code}`;
    return message.type;
  });
}

async function scrolled(desk: Desk): Promise<Spot> {
  const total = { x: 0, y: 0 };
  for (const message of await input(desk)) {
    if (message.type !== "wheel") continue;
    total.x += message.dx;
    total.y += message.dy;
  }
  return { x: Math.round(total.x), y: Math.round(total.y) };
}

async function afterScrolling(desk: Desk): Promise<ControlFromViewer[]> {
  const messages = await input(desk);
  return messages.slice(messages.findLastIndex(({ type }) => type === "wheel") + 1);
}

function forget({ page }: Desk): Promise<void> {
  return page.evaluate(() => window.harness.forgetInput());
}

async function expectInput(desk: Desk, messages: ControlFromViewer[]): Promise<void> {
  await expect.poll(() => input(desk)).toEqual(messages);
  await forget(desk);
}

async function expectTyped(desk: Desk, keys: string[]): Promise<void> {
  await expect.poll(() => typed(desk)).toEqual(keys);
  await forget(desk);
}

async function expectTapUnderFinger(desk: Desk, fingers: Fingers, spot: Spot): Promise<Spot> {
  fingers.rest(1);
  await fingers.tap(spot);
  await expect.poll(() => input(desk)).toHaveLength(2);
  expect((await desk.read()).packets).toEqual([]);
  const [first] = await input(desk);
  if (first?.type !== "button" || first.x === undefined || first.y === undefined) {
    throw new Error("the tap did not click");
  }
  const { x, y } = first;
  const expected = onHost(spot, await pictureOnScreen(desk));
  expect(x).toBeCloseTo(expected.x, -2);
  expect(y).toBeCloseTo(expected.y, -2);
  await forget(desk);
  return { x, y };
}

async function hold(desk: Desk, fingers: Fingers, spot: Spot): Promise<void> {
  const before = await desk.page.evaluate(() => window.harness.vibrations);
  await fingers.put(spot);
  await desk.page.waitForFunction((count) => window.harness.vibrations > count, before);
}

async function showCursor(desk: Desk, displayWidth: number): Promise<void> {
  await desk.page.evaluate((width) => {
    window.harness.showCursor(undefined, width);
    window.harness.moveCursor(32_768, 32_768);
  }, displayWidth);
  await expect.poll(() => desk.colorAt(MIDDLE.x, MIDDLE.y)).toBe("cursor");
}

async function pictureOnScreen({ page }: Desk): Promise<Box> {
  const video = await page.locator("#video").evaluate((element) => {
    const { x, y, width, height } = element.getBoundingClientRect();
    return { x, y, width, height };
  });
  const height = (video.width * 9) / 16;
  return { ...video, y: video.y + (video.height - height) / 2, height };
}

async function expectPictureWidth(desk: Desk, width: number): Promise<void> {
  await expect.poll(async () => (await pictureOnScreen(desk)).width).toBeCloseTo(width, 0);
}

function browserView(page: Page): Promise<{ scrolled: number; zoom: number }> {
  return page.evaluate(() => ({ scrolled: scrollY, zoom: visualViewport?.scale ?? 0 }));
}

async function resizeTo(page: Page, height: number): Promise<void> {
  const resized = page.evaluate(
    () =>
      new Promise<void>((resolve) => {
        visualViewport?.addEventListener("resize", () => resolve(), { once: true });
      }),
  );
  await page.setViewportSize({ width: PHONE.width, height });
  await resized;
}

function focused({ page }: Desk): Promise<string | undefined> {
  return page.evaluate(() => document.activeElement?.tagName);
}

function openKeyboard({ page }: Desk): Promise<void> {
  return page.evaluate(() => window.harness.viewer.openKeyboard());
}

function toggleModifier({ page }: Desk, modifier: ModifierKey): Promise<void> {
  return page.evaluate((key) => window.harness.viewer.toggleModifier(key), modifier);
}

async function insert(ime: CDPSession, text: string): Promise<void> {
  await ime.send("Input.insertText", { text });
}

async function compose(ime: CDPSession, text: string): Promise<void> {
  const key = { key: "Unidentified", windowsVirtualKeyCode: 229 };
  await ime.send("Input.dispatchKeyEvent", { type: "rawKeyDown", ...key });
  await ime.send("Input.imeSetComposition", {
    text,
    selectionStart: text.length,
    selectionEnd: text.length,
  });
  await ime.send("Input.dispatchKeyEvent", { type: "keyUp", ...key });
}

test("taps click and double-click, holding right-clicks or drags", async ({ desk, fingers }) => {
  const start = { x: 100, y: 200 };
  await fingers.tap(start);
  await expectInput(desk, click(0, start));

  fingers.rest(1);
  await fingers.tap(start);
  await fingers.tap({ x: 110, y: 208 });
  await expectInput(desk, [...click(0, start), ...click(0, start)]);

  fingers.rest(1);
  await fingers.tap({ x: 110, y: 208 });
  await expectInput(desk, click(0, { x: 110, y: 208 }));

  await hold(desk, fingers, start);
  expect(await input(desk)).toEqual([]);
  await fingers.lift();
  await expectInput(desk, click(2, start));

  const end = { x: 300, y: 300 };
  await hold(desk, fingers, start);
  await fingers.slide([end]);
  await expect.poll(async () => (await desk.read()).packets.at(-1)).toMatchObject(onHost(end));
  expect(await input(desk)).toEqual([press(0, start)]);
  await fingers.lift();
  await expectInput(desk, [press(0, start), release(0, end)]);
});

test("a swipe scrolls and glides until a tap or a second finger", async ({ desk, fingers }) => {
  await showCursor(desk, 800);
  const start = { x: 200, y: 350 };
  await fingers.put(start);
  await fingers.slide([{ x: 160, y: 190 }]);
  await expect.poll(() => scrolled(desk)).toEqual({ x: 80, y: 320 });
  expect((await desk.read()).packets.at(-1)).toMatchObject(onHost(start));
  await fingers.lift();
  await expect.poll(async () => (await scrolled(desk)).y).toBeGreaterThan(400);
  await fingers.tap(MIDDLE);
  fingers.rest(1);
  await fingers.tap(MIDDLE);
  await expect.poll(() => afterScrolling(desk)).toEqual(click(0, MIDDLE));
  await forget(desk);

  await fingers.put(start);
  await fingers.slide([{ x: 200, y: 250 }]);
  await fingers.put({ x: 260, y: 250 });
  await fingers.slide([
    { x: 170, y: 250 },
    { x: 290, y: 250 },
  ]);
  await expectPictureWidth(desk, 800);
  await fingers.lift();
  fingers.rest(1);
  await fingers.tap(MIDDLE);
  await expect.poll(() => afterScrolling(desk)).toHaveLength(2);
  expect(await scrolled(desk)).toEqual({ x: 0, y: 200 });
});

test("pinching zooms the picture and nothing else", async ({ desk, fingers }) => {
  const { page } = desk;
  await showCursor(desk, 640);
  await fingers.put({ x: 150, y: 250 }, { x: 250, y: 250 });
  await fingers.slide([
    { x: 50, y: 250 },
    { x: 350, y: 250 },
  ]);
  await expectPictureWidth(desk, 1200);
  await fingers.liftLast();
  await fingers.slide([{ x: 150, y: 350 }]);
  await fingers.lift();

  const target = { x: 100, y: 330 };
  const { x, y } = await expectTapUnderFinger(desk, fingers, target);
  await page.evaluate(([across, down]) => window.harness.moveCursor(across, down), [x, y] as const);
  await expect.poll(() => desk.colorAt(target.x, target.y)).toBe("cursor");
  expect(await desk.colorAt(target.x + 25, target.y)).toBe("picture");

  expect(await desk.colorAt(200, FRAME.y + 3)).toBe("picture");
  expect(await desk.colorAt(200, FRAME.y - 3)).toBe("other");
  expect(await desk.colorAt(200, FRAME.y + FRAME.height + 3)).toBe("other");

  await fingers.put({ x: 40, y: 250 }, { x: 60, y: 250 });
  await fingers.slide([
    { x: 40, y: 250 },
    { x: 380, y: 250 },
  ]);
  await expectPictureWidth(desk, 2400);
  await fingers.slide([
    { x: 180, y: 250 },
    { x: 200, y: 250 },
  ]);
  await fingers.lift();
  await expectPictureWidth(desk, 400);
  expect(await pictureOnScreen(desk)).toEqual(PICTURE);
  await expectTapUnderFinger(desk, fingers, target);
});

test("types what the keyboard writes, corrects and combines", async ({ desk, fingers, ime }) => {
  const { page } = desk;
  await openKeyboard(desk);
  await insert(ime, "Hey 👋");
  await page.keyboard.press("Enter");
  await page.keyboard.press("Backspace");
  await expectTyped(desk, ['"Hey 👋"', ...stroke("Enter"), ...stroke("Backspace")]);

  for (const word of ["t", "te", "teh"]) await compose(ime, word);
  await insert(ime, "the");
  await insert(ime, " ");
  const erased = [...stroke("Backspace"), ...stroke("Backspace")];
  await expectTyped(desk, ['"t"', '"e"', '"h"', ...erased, '"he"', ...stroke("Space")]);

  await toggleModifier(desk, "MetaLeft");
  await compose(ime, "c");
  await compose(ime, "d");
  await page.evaluate(() => window.harness.viewer.pressKey("ArrowLeft"));
  await expectTyped(desk, [
    "+MetaLeft",
    ...stroke("KeyC"),
    "-MetaLeft",
    '"d"',
    ...stroke("ArrowLeft"),
  ]);

  await compose(ime, "cat");
  await fingers.tap(MIDDLE);
  await compose(ime, "s");
  await expectTyped(desk, ['"cat"', "button", "button", '"s"']);
  expect(await focused(desk)).toBe("TEXTAREA");

  await resizeTo(page, PHONE.height - 300);
  expect(await focused(desk)).toBe("TEXTAREA");
  await resizeTo(page, PHONE.height);
  expect((await desk.read()).keyboard).toEqual([
    { open: true, modifiers: [] },
    { open: true, modifiers: ["MetaLeft"] },
    { open: true, modifiers: [] },
    { open: false, modifiers: [] },
  ]);
});

test("a mouse still works next to touch", async ({ desk, fingers }) => {
  const { page } = desk;
  const [start, end] = [
    { x: 100, y: 200 },
    { x: 300, y: 300 },
  ];
  await fingers.tap(MIDDLE);
  await expectInput(desk, click(0, MIDDLE));
  await page.mouse.move(start.x, start.y);
  await page.mouse.down();
  await page.mouse.move(end.x, end.y);
  await expect.poll(async () => (await desk.read()).packets.at(-1)).toMatchObject(onHost(end));
  await page.mouse.up();
  await page.mouse.click(end.x, end.y, { button: "right" });
  await page.mouse.wheel(0, 120);
  await expectInput(desk, [
    press(0, start),
    release(0, end),
    ...click(2, end),
    { type: "wheel", dx: 0, dy: 120 },
  ]);
});

test("swipes outside the picture still scroll the page", async ({ desk }) => {
  const { page } = desk;
  await desk.start();
  await desk.plays();
  const fingers = await Fingers.on(page);
  await fingers.put({ x: 200, y: 700 });
  await fingers.slide([{ x: 200, y: 550 }]);
  await fingers.lift();
  await expect.poll(async () => (await browserView(page)).scrolled).toBeGreaterThan(50);
  expect(await input(desk)).toEqual([]);
});

test("a modifier does not wait behind a whole word", async ({ desk, fingers: _fingers, ime }) => {
  await openKeyboard(desk);
  await toggleModifier(desk, "MetaLeft");
  await insert(ime, "hello");
  await insert(ime, "q");
  await expectTyped(desk, ['"hello"', '"q"']);
});

test("a mouse takes over from a glide", async ({ desk, fingers }) => {
  const { page } = desk;
  await fingers.put({ x: 200, y: 350 });
  await fingers.slide([{ x: 200, y: 150 }]);
  await fingers.lift();
  await page.mouse.move(100, 200);
  await page.mouse.down();
  await page.mouse.move(300, 200, { steps: 10 });
  await page.mouse.up();
  const sincePress = async () => {
    const messages = await input(desk);
    return messages.slice(messages.findIndex(({ type }) => type === "button"));
  };
  await expect
    .poll(async () => (await sincePress()).filter(({ type }) => type === "button"))
    .toHaveLength(2);
  expect((await sincePress()).map(({ type }) => type)).toEqual(["button", "button"]);
});

test("a zoomed picture does not widen the page", async ({ desk, fingers }) => {
  await fingers.put({ x: 150, y: 250 }, { x: 250, y: 250 });
  await fingers.slide([
    { x: 50, y: 250 },
    { x: 350, y: 250 },
  ]);
  await fingers.lift();
  await expectPictureWidth(desk, 1200);
  expect(await desk.page.evaluate(() => document.documentElement.scrollWidth)).toBe(PHONE.width);
});

test("typing leaves a scrolled page where it is", async ({ desk, ime }) => {
  const { page } = desk;
  await desk.open();
  await page.evaluate(() => {
    document.body.style.paddingTop = "1200px";
    scrollTo(0, 1100);
  });
  await desk.connect();
  await desk.plays();
  await openKeyboard(desk);
  await insert(ime, "a");
  await expectTyped(desk, ['"a"']);
  expect(await browserView(page)).toEqual({ scrolled: 1100, zoom: 1 });
});
