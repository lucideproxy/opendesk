export type Size = { width: number; height: number };
export type Point = { x: number; y: number };
export type Box = Point & Size;

const FULL_RANGE = 65_535;

function pixels(value: string): number {
  return Number.parseFloat(value) || 0;
}

function pictureScale(horizontal: number, vertical: number, fit: string): number {
  switch (fit) {
    case "cover":
      return Math.max(horizontal, vertical);
    case "none":
      return 1;
    case "scale-down":
      return Math.min(horizontal, vertical, 1);
    default:
      return Math.min(horizontal, vertical);
  }
}

function pictureSize(frame: Size, picture: Size, fit: string): Size {
  if (fit === "fill") return frame;
  const horizontal = frame.width / picture.width;
  const vertical = frame.height / picture.height;
  const scale = pictureScale(horizontal, vertical, fit);
  return { width: picture.width * scale, height: picture.height * scale };
}

function alongAxis(position: string, room: number): number {
  let offset = 0;
  for (const [, sign, amount, unit] of position.matchAll(/([+-]?)\s*([\d.]+)(%|px)/g)) {
    const length = unit === "%" ? (Number(amount) / 100) * room : Number(amount);
    offset += sign === "-" ? -length : length;
  }
  return offset;
}

function pictureOffset(objectPosition: string, room: Size): Point {
  const [x = "50%", y = "50%"] = objectPosition.match(/calc\([^)]*\)|\S+/g) ?? [];
  return { x: alongAxis(x, room.width), y: alongAxis(y, room.height) };
}

export function contentBox(video: HTMLVideoElement, display: Size | null): Box | null {
  const picture =
    video.videoWidth > 0 ? { width: video.videoWidth, height: video.videoHeight } : display;
  if (!picture) return null;
  const outer = video.getBoundingClientRect();
  const scale = video.offsetWidth > 0 ? outer.width / video.offsetWidth : 1;
  const style = getComputedStyle(video);
  const left = pixels(style.borderLeftWidth) + pixels(style.paddingLeft);
  const right = pixels(style.borderRightWidth) + pixels(style.paddingRight);
  const top = pixels(style.borderTopWidth) + pixels(style.paddingTop);
  const bottom = pixels(style.borderBottomWidth) + pixels(style.paddingBottom);
  const frame = {
    width: outer.width / scale - left - right,
    height: outer.height / scale - top - bottom,
  };
  if (frame.width <= 0 || frame.height <= 0) return null;
  const { width, height } = pictureSize(frame, picture, style.objectFit);
  const room = { width: frame.width - width, height: frame.height - height };
  const offset = pictureOffset(style.objectPosition, room);
  return {
    x: outer.left + (left + offset.x) * scale,
    y: outer.top + (top + offset.y) * scale,
    width: width * scale,
    height: height * scale,
  };
}

function toRange(offset: number, length: number): number {
  return Math.round(Math.min(Math.max(offset / length, 0), 1) * FULL_RANGE);
}

export function toDisplayPoint(point: Point, box: Box): Point {
  return { x: toRange(point.x - box.x, box.width), y: toRange(point.y - box.y, box.height) };
}

export function fromDisplayPoint(point: Point, box: Box): Point {
  return {
    x: box.x + (point.x / FULL_RANGE) * box.width,
    y: box.y + (point.y / FULL_RANGE) * box.height,
  };
}

export function isInside(point: Point, box: Box): boolean {
  return (
    point.x >= box.x &&
    point.y >= box.y &&
    point.x <= box.x + box.width &&
    point.y <= box.y + box.height
  );
}
