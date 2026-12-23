import { crc32, deflateSync } from "node:zlib";
import { createDither } from "../client/ui/src/dither/engine.ts";

const COLS = 140;
const ROWS = 48;
const SEED = "dididesk-window";
const SECONDS = 5;
const ASLEEP_BRIGHTNESS = 0.4;
const SIGNATURE = [137, 80, 78, 71, 13, 10, 26, 10];
const EIGHT_BIT_RGBA = [8, 6, 0, 0, 0];

function chunk(type: string, data: Uint8Array): Buffer {
  const body = Buffer.concat([Buffer.from(type, "latin1"), data]);
  const length = Buffer.alloc(4);
  length.writeUInt32BE(data.length);
  const checksum = Buffer.alloc(4);
  checksum.writeUInt32BE(crc32(body));
  return Buffer.concat([length, body, checksum]);
}

function encodePng(pixels: Uint8Array): Buffer {
  const header = Buffer.alloc(13);
  header.writeUInt32BE(COLS, 0);
  header.writeUInt32BE(ROWS, 4);
  header.set(EIGHT_BIT_RGBA, 8);
  const stride = COLS * 4;
  const lines = Buffer.alloc((stride + 1) * ROWS);
  for (let row = 0; row < ROWS; row += 1)
    lines.set(pixels.subarray(row * stride, (row + 1) * stride), row * (stride + 1) + 1);
  return Buffer.concat([
    Buffer.from(SIGNATURE),
    chunk("IHDR", header),
    chunk("IDAT", deflateSync(lines, { level: 9 })),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

function asleep(pixels: Uint8Array): Uint8Array {
  const gray = pixels.slice();
  for (let index = 0; index < gray.length; index += 4) {
    const [red = 0, green = 0, blue = 0] = gray.subarray(index, index + 3);
    const light = (0.2126 * red + 0.7152 * green + 0.0722 * blue) * ASLEEP_BRIGHTNESS;
    gray.fill(Math.round(light), index, index + 3);
  }
  return gray;
}

export function deskPictures(): { awake: Buffer; asleep: Buffer } {
  const dither = createDither({ scene: "desk", seed: SEED, cols: COLS, rows: ROWS });
  const pixels = new Uint8Array(dither.pixels(SECONDS).buffer);
  return { awake: encodePng(pixels), asleep: encodePng(asleep(pixels)) };
}
