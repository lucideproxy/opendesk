import { encodeGamepad, type GamepadLayout, type GamepadState } from "@opendesk/protocol";
import type { InputSink } from "../input/sink.ts";
import { isSameState, NEUTRAL } from "./gamepad-state.ts";
import type { GamepadOutput } from "./output.ts";

const SHORTEST_INTERVAL_MS = 8;
const REPEAT_INTERVAL_MS = 100;

export class PacketCounter {
  last = 0;

  next(): number {
    this.last = (this.last + 1) >>> 0;
    return this.last;
  }
}

export class VirtualOutput implements GamepadOutput {
  private isReady = false;
  private sent: GamepadState = NEUTRAL;
  private sentAt = Number.NEGATIVE_INFINITY;

  constructor(
    private readonly layout: GamepadLayout,
    private readonly sink: InputSink,
    private readonly counter: PacketCounter,
  ) {
    this.announce(layout);
  }

  setReady(isReady: boolean): void {
    this.isReady = isReady;
    if (!isReady) this.sent = NEUTRAL;
  }

  send(state: GamepadState, now: number): void {
    if (!this.isReady) return;
    const elapsed = now - this.sentAt;
    const wait = isSameState(state, this.sent) ? REPEAT_INTERVAL_MS : SHORTEST_INTERVAL_MS;
    if (elapsed < wait) return;
    this.sendPacket(state);
    this.sentAt = now;
  }

  release(): void {
    if (isSameState(this.sent, NEUTRAL)) return;
    this.sendPacket(NEUTRAL);
    this.announce(this.layout);
  }

  dispose(): void {
    this.announce("off");
  }

  private sendPacket(state: GamepadState): void {
    this.sink.sendPointer(encodeGamepad({ ...state, sequence: this.counter.next() }));
    this.sent = state;
  }

  private announce(layout: GamepadLayout | "off"): void {
    this.sink.sendControl({ type: "gamepad", layout, sequence: this.counter.last });
  }
}
