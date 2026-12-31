import { type ControlFromViewer, GAMEPAD_STICK_RANGE, type GamepadState } from "@opendesk/protocol";
import type { InputSink } from "../input/sink.ts";
import type { GamepadOutput } from "./output.ts";

const STICK_PRESS = 0.5;
const STICK_LET_GO = 0.4;
const TRIGGER_PRESS = 128;
const TRIGGER_LET_GO = 96;
const DEAD_ZONE = 0.15;
const PIXELS_PER_SECOND = 1400;
const LONGEST_STEP_MS = 50;

type Binding = {
  isDown: (state: GamepadState, wasDown: boolean) => boolean;
  message: (down: boolean) => ControlFromViewer;
};

const key = (code: string) => (down: boolean) => ({ type: "key" as const, code, down });
const click = (mouseButton: number) => (down: boolean) => ({
  type: "button" as const,
  button: mouseButton,
  down,
});

function button(index: number, code: string): Binding {
  return { isDown: ({ buttons }) => (buttons & (1 << index)) !== 0, message: key(code) };
}

function stick(axis: "leftX" | "leftY", direction: 1 | -1, code: string): Binding {
  return {
    isDown: (state, wasDown) =>
      (state[axis] * direction) / GAMEPAD_STICK_RANGE > (wasDown ? STICK_LET_GO : STICK_PRESS),
    message: key(code),
  };
}

function trigger(side: "leftTrigger" | "rightTrigger", mouseButton: number): Binding {
  return {
    isDown: (state, wasDown) => state[side] >= (wasDown ? TRIGGER_LET_GO : TRIGGER_PRESS),
    message: click(mouseButton),
  };
}

const BINDINGS: readonly Binding[] = [
  button(0, "Enter"),
  button(1, "Escape"),
  button(2, "Space"),
  button(3, "KeyE"),
  button(4, "KeyQ"),
  button(5, "KeyR"),
  button(8, "Tab"),
  button(9, "KeyP"),
  button(10, "ShiftLeft"),
  button(11, "KeyF"),
  button(12, "ArrowUp"),
  button(13, "ArrowDown"),
  button(14, "ArrowLeft"),
  button(15, "ArrowRight"),
  stick("leftY", -1, "KeyW"),
  stick("leftY", 1, "KeyS"),
  stick("leftX", -1, "KeyA"),
  stick("leftX", 1, "KeyD"),
  trigger("leftTrigger", 2),
  trigger("rightTrigger", 0),
];

export class MappedOutput implements GamepadOutput {
  private readonly held = new Set<Binding>();
  private movedAt: number | null = null;

  constructor(
    private readonly sink: InputSink,
    private readonly movePointer: (dx: number, dy: number) => void,
  ) {}

  send(state: GamepadState, now: number): void {
    this.move(state, now);
    for (const binding of BINDINGS) {
      const wasDown = this.held.has(binding);
      const isDown = binding.isDown(state, wasDown);
      if (isDown !== wasDown) this.press(binding, isDown);
    }
  }

  release(): void {
    this.movedAt = null;
    for (const binding of [...this.held]) this.press(binding, false);
  }

  forgetHeld(): void {
    this.held.clear();
  }

  dispose(): void {
    this.release();
  }

  private press(binding: Binding, down: boolean): void {
    if (down) this.held.add(binding);
    else this.held.delete(binding);
    this.sink.sendControl(binding.message(down));
  }

  private move({ rightX, rightY }: GamepadState, now: number): void {
    const elapsed = this.movedAt === null ? 0 : Math.min(now - this.movedAt, LONGEST_STEP_MS);
    this.movedAt = now;
    const x = rightX / GAMEPAD_STICK_RANGE;
    const y = rightY / GAMEPAD_STICK_RANGE;
    const tilt = Math.min(1, Math.hypot(x, y));
    if (tilt <= DEAD_ZONE || elapsed <= 0) return;
    const speed = ((tilt - DEAD_ZONE) / (1 - DEAD_ZONE)) ** 2;
    const step = (speed * PIXELS_PER_SECOND * elapsed) / 1000 / Math.hypot(x, y);
    this.movePointer(x * step, y * step);
  }
}
