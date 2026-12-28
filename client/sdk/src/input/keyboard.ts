import type { InputSink } from "./sink.ts";

type ModifierState = Pick<
  KeyboardEvent,
  "shiftKey" | "ctrlKey" | "altKey" | "metaKey" | "getModifierState"
>;

const MODIFIER = /^(Shift|Control|Alt|Meta)(Left|Right)$/;
const META = /^Meta(Left|Right)$/;
const CONTROL_KEYS = ["ControlLeft", "ControlRight", "AltRight"];
const FORWARDABLE = /^[A-Za-z0-9]{1,32}$/;

function isApple(): boolean {
  return /^(Mac|iP)/.test(navigator.platform);
}

function isCapsLockPress({ type, repeat }: KeyboardEvent): boolean {
  if (repeat) return false;
  return type === "keydown" || isApple();
}

function activeModifiers(state: ModifierState): Record<string, boolean> {
  const isAltGraph = state.getModifierState("AltGraph");
  return {
    Shift: state.shiftKey,
    Control: state.ctrlKey || isAltGraph,
    Alt: state.altKey || isAltGraph,
    Meta: state.metaKey,
  };
}

export function isForwardable({ code }: KeyboardEvent): boolean {
  return FORWARDABLE.test(code) && code !== "Unidentified";
}

export class KeyboardTracker {
  private readonly held = new Set<string>();

  constructor(private readonly sink: InputSink) {}

  get isHolding(): boolean {
    return this.held.size > 0;
  }

  get isHoldingControl(): boolean {
    return CONTROL_KEYS.some((code) => this.held.has(code));
  }

  track(event: KeyboardEvent): void {
    if (!isForwardable(event)) return;
    const { code } = event;
    this.releaseLostModifiers(event, code);
    if (code === "CapsLock") {
      if (isCapsLockPress(event)) this.tap(code);
      return;
    }
    if (event.type === "keyup") {
      this.lift(code);
      return;
    }
    if (code === "AltRight" && event.key === "AltGraph") this.release("ControlLeft");
    if (event.repeat) {
      if (!MODIFIER.test(code)) this.press(code);
      return;
    }
    this.release(code);
    this.press(code);
  }

  releaseLostModifiers(state: ModifierState, changing?: string): void {
    const active = activeModifiers(state);
    for (const code of [...this.held]) {
      const [, family = ""] = MODIFIER.exec(code) ?? [];
      if (code !== changing && active[family] === false) this.lift(code);
    }
  }

  forgetHeld(): void {
    this.held.clear();
  }

  private lift(code: string): void {
    if (META.test(code)) this.releaseSwallowedKeys();
    this.release(code);
  }

  private releaseSwallowedKeys(): void {
    for (const code of [...this.held]) if (!MODIFIER.test(code)) this.release(code);
  }

  private tap(code: string): void {
    this.press(code);
    this.release(code);
  }

  private press(code: string): void {
    this.held.add(code);
    this.sink.sendControl({ type: "key", code, down: true });
  }

  private release(code: string): void {
    if (this.held.delete(code)) this.sink.sendControl({ type: "key", code, down: false });
  }
}
