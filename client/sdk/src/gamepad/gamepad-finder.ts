export type FoundGamepad =
  | { status: "connected"; gamepad: Gamepad }
  | { status: "missing" | "unrecognized" | "blocked"; gamepad: null };

function connectedGamepads(): Gamepad[] | null {
  if (typeof navigator.getGamepads !== "function") return null;
  try {
    return navigator.getGamepads().filter((gamepad) => gamepad?.connected === true) as Gamepad[];
  } catch {
    return null;
  }
}

export class GamepadFinder {
  private index: number | null = null;

  find(): FoundGamepad {
    const gamepads = connectedGamepads();
    if (!gamepads) return { status: "blocked", gamepad: null };
    const usable = gamepads.filter(({ mapping }) => mapping === "standard");
    const gamepad = usable.find(({ index }) => index === this.index) ?? usable[0];
    this.index = gamepad?.index ?? null;
    if (gamepad) return { status: "connected", gamepad };
    return { status: gamepads.length > 0 ? "unrecognized" : "missing", gamepad: null };
  }
}
