import {
  type ControlFromHost,
  isNewer,
  MAX_CURSOR_SHAPES,
  type PointerPacket,
} from "@dididesk/protocol";
import type { Point } from "../input/content-box.ts";
import { type CursorShape, toCursorShape } from "./shape.ts";

export type CursorAppearance =
  | { mode: "shape"; shape: CursorShape | null; displayWidth: number }
  | { mode: "hidden" }
  | { mode: "video" };

export class CursorState {
  onChange: () => void = () => undefined;
  private readonly shapes = new Map<number, CursorShape>();
  private currentAppearance: CursorAppearance = { mode: "video" };
  private lastDisplayWidth: number | null = null;
  private currentPosition: (Point & { sequence: number }) | null = null;

  get appearance(): CursorAppearance {
    return this.currentAppearance;
  }

  get position(): Point | null {
    return this.currentPosition;
  }

  get displayWidth(): number | null {
    return this.lastDisplayWidth;
  }

  receive(message: ControlFromHost): void {
    if (message.type === "cursor-shape") {
      this.remember(message.id, toCursorShape(message));
      return;
    }
    if (message.type !== "cursor") return;
    if (message.mode === "shape") this.lastDisplayWidth = message.displayWidth;
    this.currentAppearance =
      message.mode === "shape"
        ? {
            mode: "shape",
            shape: this.shapes.get(message.id) ?? null,
            displayWidth: message.displayWidth,
          }
        : { mode: message.mode };
    this.onChange();
  }

  move(packet: PointerPacket): void {
    if (packet.kind !== "absolute") return;
    const { x, y, sequence } = packet;
    if (this.currentPosition && !isNewer(sequence, this.currentPosition.sequence)) return;
    this.currentPosition = { x, y, sequence };
    this.onChange();
  }

  private remember(id: number, shape: CursorShape): void {
    this.shapes.delete(id);
    this.shapes.set(id, shape);
    for (const oldest of this.shapes.keys()) {
      if (this.shapes.size <= MAX_CURSOR_SHAPES) break;
      this.shapes.delete(oldest);
    }
  }
}
