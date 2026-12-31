import { type Box, contentBox, type Point, type Size } from "./content-box.ts";

const LARGEST_SCALE = 6;

export type Pair = readonly [Point, Point];

function span([a, b]: Pair): number {
  return Math.max(Math.hypot(a.x - b.x, a.y - b.y), 1);
}

function middle([a, b]: Pair): Point {
  return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
}

function keepInView(
  offset: number,
  start: number,
  length: number,
  room: number,
  scale: number,
): number {
  const left = Math.max(0, start);
  const right = Math.min(room * scale, start + length);
  if (right - left <= room) return (room - right - left) / 2;
  return Math.min(Math.max(offset, room - right), -left);
}

export class PictureZoom {
  onChange: () => void = () => undefined;
  private scale = 1;
  private offset: Point = { x: 0, y: 0 };
  private readonly original: { transform: string; transformOrigin: string; clipPath: string };
  private readonly container: { element: HTMLElement; overflow: string } | null;
  private readonly resizeObserver: ResizeObserver;

  constructor(
    private readonly video: HTMLVideoElement,
    private readonly display: () => Size | null,
  ) {
    const { transform, transformOrigin, clipPath } = video.style;
    this.original = { transform, transformOrigin, clipPath };
    const element = video.parentElement;
    this.container = element && { element, overflow: element.style.overflow };
    this.resizeObserver = new ResizeObserver(() => {
      if (this.scale > 1) this.show(this.scale, this.offset);
    });
    this.resizeObserver.observe(video);
  }

  frame(): Box {
    const { left, top, width, height } = this.video.getBoundingClientRect();
    return {
      x: left - this.offset.x,
      y: top - this.offset.y,
      width: width / this.scale,
      height: height / this.scale,
    };
  }

  pinch(before: Pair, after: Pair): void {
    const scale = Math.min(Math.max((this.scale * span(after)) / span(before), 1), LARGEST_SCALE);
    const growth = scale / this.scale;
    const { x, y } = this.frame();
    const from = middle(before);
    const to = middle(after);
    this.show(scale, {
      x: to.x - x - (from.x - x - this.offset.x) * growth,
      y: to.y - y - (from.y - y - this.offset.y) * growth,
    });
  }

  dispose(): void {
    this.resizeObserver.disconnect();
    this.onChange = () => undefined;
    this.restore();
  }

  private restore(): void {
    Object.assign(this.video.style, this.original);
    if (this.container) this.container.element.style.overflow = this.container.overflow;
  }

  private show(scale: number, offset: Point): void {
    const picture = contentBox(this.video, this.display());
    if (!picture) return;
    const frame = this.frame();
    const growth = scale / this.scale;
    const start = {
      x: (picture.x - frame.x - this.offset.x) * growth,
      y: (picture.y - frame.y - this.offset.y) * growth,
    };
    this.scale = scale;
    this.offset =
      scale === 1
        ? { x: 0, y: 0 }
        : {
            x: keepInView(offset.x, start.x, picture.width * growth, frame.width, scale),
            y: keepInView(offset.y, start.y, picture.height * growth, frame.height, scale),
          };
    this.place(frame);
    this.onChange();
  }

  private place({ width, height }: Size): void {
    if (this.scale === 1) {
      this.restore();
      return;
    }
    if (this.container) this.container.element.style.overflow = "clip";
    const { scale } = this;
    const { x, y } = this.offset;
    const hidden = [-y, width * scale - width + x, height * scale - height + y, -x];
    const [top = 0, right = 0, bottom = 0, left = 0] = hidden.map((length) => length / scale);
    Object.assign(this.video.style, {
      transformOrigin: "0 0",
      transform: `translate(${x}px, ${y}px) scale(${scale})`,
      clipPath: `inset(${top}px ${right}px ${bottom}px ${left}px)`,
    });
  }
}
