import { type Box, isInside, type Point } from "../input/content-box.ts";
import { holdsPointerLock } from "../tree-scope.ts";

export type LocalPointerOptions = {
  surface: HTMLElement;
  measure: () => Box | null;
  changed: () => void;
  moved: () => void;
  signal: AbortSignal;
};

export class LocalPointer {
  private overPicture: Point | null = null;

  constructor(private readonly options: LocalPointerOptions) {
    const { surface, changed, signal } = options;
    for (const name of ["pointerdown", "pointermove", "pointerup"] as const) {
      surface.addEventListener(name, (event) => this.follow(event), { signal });
    }
    surface.addEventListener("pointerleave", () => this.set(null), { signal });
    surface.ownerDocument.addEventListener("pointerlockchange", changed, { signal });
  }

  get position(): Point | null {
    return holdsPointerLock(this.options.surface) ? null : this.overPicture;
  }

  stepAside(): void {
    this.set(null);
  }

  private follow(event: PointerEvent): void {
    if (!event.isPrimary) return;
    const box = event.pointerType === "touch" ? null : this.options.measure();
    const point = { x: event.clientX, y: event.clientY };
    this.set(box && isInside(point, box) ? point : null);
  }

  private set(point: Point | null): void {
    const hasCrossed = (this.overPicture === null) !== (point === null);
    this.overPicture = point;
    if (hasCrossed) this.options.changed();
    else if (point) this.options.moved();
  }
}
