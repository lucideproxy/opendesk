import {
  type Box,
  contentBox,
  fromDisplayPoint,
  type Point,
  type Size,
} from "../input/content-box.ts";
import { FramePacer } from "../input/frame-pacer.ts";
import { CursorOverlay, type Placement } from "./cursor-overlay.ts";
import { canBeCssCursor, cssCursor } from "./cursor-size.ts";
import type { CursorState } from "./cursor-state.ts";
import { visibleArea } from "./visible-area.ts";
import type { CursorShape } from "./shape.ts";
import { LocalPointer } from "./local-pointer.ts";

export type CursorViewOptions = {
  state: CursorState;
  video: HTMLVideoElement;
  controlled: HTMLElement | null;
  display: () => Size | null;
  frame: () => Box;
  fail: (error: unknown) => void;
};

export class CursorView {
  private readonly lifetime = new AbortController();
  private readonly overlay: CursorOverlay;
  private readonly localPointer: LocalPointer | null;
  private readonly resizeObserver: ResizeObserver;
  private readonly pacer = new FramePacer(() => this.render());
  private readonly originalCursor: string;
  private localCursor: string;
  private built: { shape: CursorShape; scale: number; css: string } | null = null;

  constructor(private readonly options: CursorViewOptions) {
    const { state, video, controlled, fail } = options;
    const { signal } = this.lifetime;
    this.originalCursor = controlled?.style.cursor ?? "";
    this.localCursor = this.originalCursor;
    this.overlay = new CursorOverlay(video, fail);
    this.localPointer =
      controlled &&
      new LocalPointer({
        surface: controlled,
        measure: () => this.measure(),
        changed: () => this.render(),
        moved: () => this.pacer.request(),
        signal,
      });
    this.resizeObserver = new ResizeObserver(() => this.pacer.request());
    this.resizeObserver.observe(video);
    video.addEventListener("resize", () => this.pacer.request(), { signal });
    video.ownerDocument.addEventListener(
      "fullscreenchange",
      () => {
        this.overlay.followFullscreen();
        this.pacer.request();
      },
      { signal },
    );
    video.ownerDocument.addEventListener("scroll", () => this.pacer.request(), {
      signal,
      capture: true,
      passive: true,
    });
    state.onChange = () => this.pacer.request();
    this.render();
  }

  refresh(): void {
    this.pacer.request();
  }

  showHostPosition(): void {
    this.localPointer?.stepAside();
  }

  dispose(): void {
    this.lifetime.abort();
    this.options.state.onChange = () => undefined;
    this.resizeObserver.disconnect();
    this.pacer.cancel();
    this.overlay.dispose();
    this.setLocalCursor(this.originalCursor);
  }

  private measure(): Box | null {
    return contentBox(this.options.video, this.options.display());
  }

  private render(): void {
    const box = this.measure();
    const pointer = this.localPointer?.position ?? null;
    if (pointer) {
      this.renderAtPointer(this.placeShape(pointer, box));
      return;
    }
    this.setLocalCursor(this.originalCursor);
    const { position } = this.options.state;
    this.renderOverlay(this.placeShape(box && position && fromDisplayPoint(position, box), box));
  }

  private renderAtPointer(placement: Placement | null): void {
    if (placement && !canBeCssCursor(placement)) {
      this.setLocalCursor("none");
      this.renderOverlay(placement);
      return;
    }
    this.renderOverlay(null);
    if (placement) this.setLocalCursor(this.buildCursor(placement));
    else this.setLocalCursor(this.options.state.appearance.mode === "shape" ? "default" : "none");
  }

  private placeShape(at: Point | null, box: Box | null): Placement | null {
    const { appearance } = this.options.state;
    if (!at || !box || appearance.mode !== "shape" || !appearance.shape) return null;
    return {
      shape: appearance.shape,
      at,
      scale: box.width / appearance.displayWidth,
      visible: visibleArea(this.options.video, box, this.options.frame()),
    };
  }

  private buildCursor({ shape, scale }: Placement): string {
    if (this.built?.shape !== shape || this.built.scale !== scale) {
      this.built = { shape, scale, css: cssCursor(shape, scale) };
    }
    return this.built.css;
  }

  private renderOverlay(placement: Placement | null): void {
    if (placement) this.overlay.show(placement);
    else this.overlay.hide();
  }

  private setLocalCursor(cursor: string): void {
    const { controlled } = this.options;
    if (!controlled || this.localCursor === cursor) return;
    this.localCursor = cursor;
    controlled.style.cursor = cursor;
  }
}
