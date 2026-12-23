import { decodeTimingBits, TIMING_CELLS, type TimingCode } from "@dididesk/protocol";

const CHANNELS = 4;
const WHITE_THRESHOLD = 128;

export function decodeRow(pixels: Uint8ClampedArray): TimingCode | null {
  if (pixels.length !== TIMING_CELLS * CHANNELS) return null;
  const bits = Array.from(
    { length: TIMING_CELLS },
    (_, cell) => (pixels[cell * CHANNELS + 1] ?? 0) >= WHITE_THRESHOLD,
  );
  return decodeTimingBits(bits);
}
