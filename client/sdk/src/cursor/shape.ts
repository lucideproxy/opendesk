import type { ControlFromHost } from "@dididesk/protocol";

type ShapeMessage = Extract<ControlFromHost, { type: "cursor-shape" }>;

const HEADER_CHARACTERS = 32;
const WIDTH_OFFSET = 16;
const HEIGHT_OFFSET = 20;

export type CursorShape = Omit<ShapeMessage, "type" | "id"> & {
  pixelWidth: number;
  pixelHeight: number;
  decode: () => Promise<ImageBitmap>;
};

function toBytes(base64: string): Uint8Array<ArrayBuffer> {
  return Uint8Array.from(atob(base64), (character) => character.charCodeAt(0));
}

function readPixelSize(image: string): { pixelWidth: number; pixelHeight: number } {
  const header = new DataView(toBytes(image.slice(0, HEADER_CHARACTERS)).buffer);
  return {
    pixelWidth: header.getUint32(WIDTH_OFFSET),
    pixelHeight: header.getUint32(HEIGHT_OFFSET),
  };
}

export function toCursorShape(message: ShapeMessage): CursorShape {
  const { width, height, hotspotX, hotspotY, image } = message;
  let bitmap: Promise<ImageBitmap> | null = null;
  const decode = () =>
    (bitmap ??= createImageBitmap(new Blob([toBytes(image)], { type: "image/png" })));
  return { width, height, hotspotX, hotspotY, image, ...readPixelSize(image), decode };
}
