import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import { type ControlFromViewer, decodeGamepad, decodePointer } from "@opendesk/protocol";
import type { GamepadMode, GamepadReport } from "../../src/index.ts";
import { type Controls, fakeGamepad } from "../fake-gamepad.ts";
import { inputOnly } from "../input-messages.ts";
import type { FakePeerConnection } from "./support/fake-peer.ts";
import { plugIn } from "./support/gamepads.ts";
import { defineValue } from "./support/page.ts";
import { setStage, type ViewOptions } from "./support/viewer.ts";

let stage: Awaited<ReturnType<typeof setStage>>;
let now: number;
let hasFocus: boolean;
const reports: GamepadReport[] = [];

beforeEach(async () => {
  stage = await setStage();
  now = 1000;
  hasFocus = true;
  reports.length = 0;
  defineValue(document, "hasFocus", () => hasFocus);
  hold();
});
afterEach(() => stage.strike());

function hold(controls: Controls = {}): void {
  plugIn(fakeGamepad(controls));
}

function frame(elapsed = 16): void {
  now += elapsed;
  stage.page.frames.tick(now);
}

async function start(mode: GamepadMode | null, options: ViewOptions = {}) {
  const viewer = stage.view(options);
  viewer.session.on("gamepad", (report) => reports.push(report));
  viewer.session.setGamepad(mode);
  await viewer.reaches("connected");
  return { viewer, ...watch(stage.host.peer) };
}

function watch(peer: FakePeerConnection) {
  const control = () => inputOnly(peer.control.control);
  const packets = () => peer.pointer.packets.map(decodeGamepad).filter((packet) => packet !== null);
  const moves = () => peer.pointer.packets.map(decodePointer).filter((packet) => packet !== null);
  const answer = (status: "ready" | "failed" | "driver-missing", layout: "xbox" | "playstation") =>
    peer.control.deliver({ type: "gamepad", layout, status });
  return { control, packets, moves, answer };
}

describe("off", () => {
  test("nothing is read or sent until someone turns it on", async () => {
    let reads = 0;
    defineValue(navigator, "getGamepads", () => {
      reads += 1;
      return [fakeGamepad({ down: [0] })];
    });
    const { control, packets } = await start(null);
    frame();
    expect([reads, control(), packets(), reports]).toEqual([0, [], [], []]);
  });

  test.each([{ viewOnly: true }, { input: null }])("stays off with %p", async (options) => {
    hold({ down: [0], axes: [1, 0, 1, 0] });
    for (const mode of ["xbox", "keyboard"] as const) {
      const { control, packets, moves } = await start(mode, options);
      frame();
      expect([control(), packets(), moves(), reports]).toEqual([[], [], [], []]);
    }
  });

  test("stays off when the grant only allows viewing", async () => {
    stage.host.permissions = ["view"];
    const { control, packets } = await start("xbox");
    frame();
    expect([control(), packets(), reports]).toEqual([[], [], []]);
  });
});

describe("virtual controller", () => {
  test("sends states only after the host is ready", async () => {
    hold({ down: [0], triggers: [0, 1], axes: [0, -1, 0, 0] });
    const { control, packets, answer } = await start("playstation");
    expect(control()).toEqual([{ type: "gamepad", layout: "playstation", sequence: 0 }]);
    frame();
    expect(packets()).toEqual([]);
    answer("ready", "playstation");
    frame();
    expect(packets()).toEqual([
      {
        sequence: 1,
        buttons: 1,
        leftTrigger: 0,
        rightTrigger: 255,
        leftX: 0,
        leftY: -32_767,
        rightX: 0,
        rightY: 0,
      },
    ]);
    expect(reports).toEqual([
      { mode: "playstation", controller: "connected", host: "waiting" },
      { mode: "playstation", controller: "connected", host: "ready" },
    ]);
  });

  test("sends changes at most every 8 ms and repeats an unchanged state every 100 ms", async () => {
    const { packets, answer } = await start("xbox");
    answer("ready", "xbox");
    frame();
    for (let step = 0; step < 24; step++) {
      hold({ axes: [(step + 1) / 24, 0, 0, 0] });
      frame(4);
    }
    expect(packets()).toHaveLength(1 + 12);
    const before = packets().length;
    for (let step = 0; step < 50; step++) frame(10);
    expect(packets().length - before).toBe(5);
  });

  test.each(["blur", "hidden", "inert", "unplugged", "pagehide"])(
    "lets go of everything on %s",
    async (reason) => {
      hold({ down: [3] });
      const { control, packets, answer } = await start("xbox");
      answer("ready", "xbox");
      frame();
      if (reason === "blur") {
        hasFocus = false;
        stage.page.fire("window", "blur");
      } else if (reason === "hidden") {
        stage.page.setDocument("hidden", true);
        stage.page.fire("document", "visibilitychange");
      } else if (reason === "inert") {
        stage.page.surface.setAttribute("inert", "");
        frame();
      } else if (reason === "unplugged") {
        plugIn(null);
        stage.page.fire("window", "gamepaddisconnected");
      } else {
        stage.page.fire("window", "pagehide");
      }
      expect(packets().map(({ sequence, buttons }) => [sequence, buttons])).toEqual([
        [1, 8],
        [2, 0],
      ]);
      expect(control()[1]).toEqual({ type: "gamepad", layout: "xbox", sequence: 2 });
      if (reason === "pagehide") return;
      frame();
      frame();
      expect(packets()).toHaveLength(2);
    },
  );

  test("picks up again when the page is back in front", async () => {
    hold({ down: [3] });
    const { packets, answer } = await start("xbox");
    answer("ready", "xbox");
    frame();
    hasFocus = false;
    stage.page.fire("window", "blur");
    frame();
    hasFocus = true;
    frame();
    expect(packets().map(({ buttons }) => buttons)).toEqual([8, 0, 8]);
  });

  test("changing the layout keeps counting, and turning it off unplugs", async () => {
    hold({ down: [0] });
    const { viewer, control, packets, answer } = await start("xbox");
    answer("ready", "xbox");
    frame();
    viewer.session.setGamepad("playstation");
    answer("ready", "xbox");
    frame();
    expect(packets()).toHaveLength(2);
    answer("ready", "playstation");
    frame();
    viewer.session.setGamepad(null);
    frame();
    expect(control().slice(1)).toEqual([
      { type: "gamepad", layout: "xbox", sequence: 2 },
      { type: "gamepad", layout: "off", sequence: 2 },
      { type: "gamepad", layout: "playstation", sequence: 2 },
      { type: "gamepad", layout: "playstation", sequence: 4 },
      { type: "gamepad", layout: "off", sequence: 4 },
    ]);
    expect(packets().map(({ buttons }) => buttons)).toEqual([1, 0, 1, 0]);
  });

  test("stops sending when the host has no driver", async () => {
    hold({ down: [0] });
    const { packets, answer } = await start("xbox");
    answer("driver-missing", "xbox");
    frame();
    expect(packets()).toEqual([]);
    expect(reports.at(-1)?.host).toBe("driver-missing");
  });

  test("gives up on a host that never answers", async () => {
    const { viewer } = await start(null);
    jest.useFakeTimers();
    try {
      viewer.session.setGamepad("xbox");
      jest.advanceTimersByTime(7999);
      expect(reports.at(-1)?.host).toBe("waiting");
      jest.advanceTimersByTime(1);
      expect(reports.at(-1)?.host).toBe("unsupported");
    } finally {
      jest.useRealTimers();
    }
  });

  test("asks again after a reconnect", async () => {
    const { viewer } = await start("xbox");
    const dropped = stage.host.peer;
    dropped.become("failed");
    await viewer.reaches("reconnecting");
    await viewer.reaches("connected");
    expect(stage.host.peer).not.toBe(dropped);
    expect(watch(stage.host.peer).control()).toEqual([
      { type: "gamepad", layout: "xbox", sequence: 0 },
    ]);
  });
});

function nameOf(message: ControlFromViewer): string {
  if (message.type === "key") return `${message.down ? "+" : "-"}${message.code}`;
  if (message.type === "button") return `${message.down ? "+" : "-"}button${message.button}`;
  return message.type;
}

describe("keyboard and mouse", () => {
  test("presses keys without asking the host for a controller", async () => {
    const { control, packets } = await start("keyboard");
    hold({ down: [0, 12], triggers: [1, 1], axes: [1, -1, 0, 0] });
    frame();
    frame();
    hold();
    frame();
    const pressed = ["Enter", "ArrowUp", "KeyW", "KeyD", "button2", "button0"];
    expect(control().map(nameOf)).toEqual([
      ...pressed.map((key) => `+${key}`),
      ...pressed.map((key) => `-${key}`),
    ]);
    expect(packets()).toEqual([]);
    expect(reports).toEqual([{ mode: "keyboard", controller: "connected", host: "ready" }]);
  });

  test("does not flutter when a stick rests near the edge", async () => {
    const { control } = await start("keyboard");
    for (const tilt of [0.49, 0.51, 0.45, 0.51, 0.39]) {
      hold({ axes: [tilt, 0, 0, 0] });
      frame();
    }
    expect(control().map(nameOf)).toEqual(["+KeyD", "-KeyD"]);
  });

  test("the right stick moves the pointer by time, and a stall can't throw it", async () => {
    const { moves } = await start("keyboard");
    hold({ axes: [0, 0, 1, 0] });
    frame();
    expect(moves()).toEqual([]);
    frame(10);
    frame(10_000);
    expect(moves()).toEqual([
      { kind: "relative", sequence: 1, totalX: 14, totalY: 0 },
      { kind: "relative", sequence: 2, totalX: 84, totalY: 0 },
    ]);
    hold({ axes: [0, 0, 0.1, -0.1] });
    frame();
    expect(moves()).toHaveLength(2);
  });

  test("lets go when the page loses focus, once", async () => {
    const { control } = await start("keyboard");
    hold({ down: [1], triggers: [0, 1] });
    frame();
    hasFocus = false;
    stage.page.fire("window", "blur");
    frame();
    expect(control().map(nameOf)).toEqual(["+Escape", "+button0", "-Escape", "-button0"]);
  });

  test("lets go when it is turned off", async () => {
    const { viewer, control } = await start("keyboard");
    hold({ down: [1] });
    frame();
    viewer.session.setGamepad(null);
    frame();
    expect(control().map(nameOf)).toEqual(["+Escape", "-Escape"]);
  });

  test("presses again what the keyboard's release let go of", async () => {
    const { control } = await start("keyboard");
    hold({ down: [1] });
    frame();
    const { surface } = stage.page;
    surface.dispatchEvent(new KeyboardEvent("keydown", { code: "KeyA", cancelable: true }));
    stage.page.fire("surface", "blur");
    frame();
    hold();
    frame();
    const summary = control().map(nameOf);
    expect(summary).toEqual(["+Escape", "+KeyA", "release", "+Escape", "-Escape"]);
  });
});
