import { defineValue } from "./page.ts";

export function plugIn(...gamepads: (Gamepad | null)[]): void {
  defineValue(navigator, "getGamepads", () => gamepads);
}
