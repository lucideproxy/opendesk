import type { GamepadState } from "@opendesk/protocol";

export interface GamepadOutput {
  send(state: GamepadState, now: number): void;
  release(): void;
  forgetHeld?(): void;
  dispose(): void;
}
