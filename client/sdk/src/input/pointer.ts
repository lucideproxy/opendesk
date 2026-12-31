import { encodePointer } from "@opendesk/protocol";
import { holdsPointerLock } from "../tree-scope.ts";
import { type Box, isInside, type Point, toDisplayPoint } from "./content-box.ts";
import { FramePacer } from "./frame-pacer.ts";
import type { InputSink } from "./sink.ts";

const BUTTONS = [
  { mask: 1, button: 0 },
  { mask: 2, button: 2 },
  { mask: 4, button: 1 },
  { mask: 8, button: 3 },
  { mask: 16, button: 4 },
] as const;

export class PointerTracker {
  private readonly pacer = new FramePacer(() => this.sendPosition());
  private position: Point = { x: 0, y: 0 };
  private sequence = 0;
  private totalX = 0;
  private totalY = 0;
  private pressed = 0;
  private held = 0;

  constructor(
    private readonly surface: HTMLElement,
    private readonly sink: InputSink,
    private readonly measure: () => Box | null,
    private readonly frame: () => Box,
  ) {}

  get isHolding(): boolean {
    return this.held !== 0;
  }

  track(event: PointerEvent): void {
    if (!event.isPrimary) return;
    this.position = { x: event.clientX, y: event.clientY };
    if (this.isLocked) {
      this.totalX += event.movementX;
      this.totalY += event.movementY;
      this.pacer.request();
    }
    if (event.type === "pointerdown") {
      this.syncButtons(0);
      if (!this.isLocked) this.surface.setPointerCapture(event.pointerId);
    }
    if (event.buttons === this.pressed) {
      if (event.type === "pointermove" && !this.isLocked) this.pacer.request();
      return;
    }
    this.syncButtons(event.buttons);
  }

  moveTo(position: Point): void {
    this.position = position;
    this.pacer.request();
  }

  moveBy(dx: number, dy: number): void {
    this.totalX += dx;
    this.totalY += dy;
    this.sendTotals();
  }

  hold(buttons: number, position = this.position): void {
    this.position = position;
    this.syncButtons(buttons);
  }

  releaseUnlessLocked(): void {
    if (this.isLocked) return;
    for (const { mask, button } of BUTTONS) {
      if ((this.held & mask) !== 0) this.sink.sendControl({ type: "button", button, down: false });
    }
    this.held = 0;
  }

  forgetHeld(): void {
    this.held = 0;
    this.pacer.discardPending();
  }

  dispose(): void {
    this.pacer.cancel();
  }

  private get isLocked(): boolean {
    return holdsPointerLock(this.surface);
  }

  private syncButtons(buttons: number): void {
    const previous = this.pressed;
    if (buttons === previous) return;
    this.pressed = buttons;
    this.pacer.flushPending();
    const place = this.isLocked ? null : this.measure();
    const point = place && toDisplayPoint(this.position, place);
    const canPress =
      this.isLocked ||
      (place !== null && isInside(this.position, place) && isInside(this.position, this.frame()));
    for (const { mask, button } of BUTTONS) {
      const isDown = (buttons & mask) !== 0;
      if (isDown === ((previous & mask) !== 0)) continue;
      if (isDown ? !canPress : (this.held & mask) === 0) continue;
      this.held ^= mask;
      this.sink.sendControl({ type: "button", button, down: isDown, ...point });
    }
  }

  private sendPosition(): void {
    if (this.isLocked) {
      this.sendTotals();
      return;
    }
    const box = this.measure();
    if (box) this.sendPacket({ kind: "absolute", ...toDisplayPoint(this.position, box) });
  }

  private sendTotals(): void {
    this.sendPacket({
      kind: "relative",
      totalX: Math.round(this.totalX) | 0,
      totalY: Math.round(this.totalY) | 0,
    });
  }

  private sendPacket(
    packet:
      | { kind: "absolute"; x: number; y: number }
      | { kind: "relative"; totalX: number; totalY: number },
  ): void {
    this.sequence = (this.sequence + 1) >>> 0;
    this.sink.sendPointer(encodePointer({ ...packet, sequence: this.sequence }));
  }
}
