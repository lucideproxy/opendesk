export const RAMP = [
  "#000000",
  "#190b4c",
  "#2c1589",
  "#4421c9",
  "#5f3bf5",
  "#7c5cff",
  "#c6b6ff",
  "#f3efff",
] as const;

const SIDE = 8;
const THRESHOLDS = buildThresholds();
const COLORS = toPixels(RAMP);

function buildThresholds(): Float32Array {
  let order = [0];
  for (let side = 1; side < SIDE; side *= 2) {
    const last = order;
    const previousSide = side;
    order = Array.from({ length: side * side * 4 }, (_, index) => {
      const x = index % (previousSide * 2);
      const y = Math.floor(index / (previousSide * 2));
      const quadrant = [0, 2, 3, 1][(y >= previousSide ? 2 : 0) + (x >= previousSide ? 1 : 0)] ?? 0;
      return (last[(y % previousSide) * previousSide + (x % previousSide)] ?? 0) * 4 + quadrant;
    });
  }
  return Float32Array.from(order, (rank) => (rank + 0.5) / (SIDE * SIDE));
}

export function toPixels(ramp: readonly string[]): number[] {
  return ramp.map(toPixel);
}

function toPixel(hex: string, level: number): number {
  if (level === 0) return 0;
  const value = Number.parseInt(hex.slice(1), 16);
  const [red, green, blue] = [(value >> 16) & 255, (value >> 8) & 255, value & 255];
  return ((255 << 24) | (blue << 16) | (green << 8) | red) >>> 0;
}

export function quantize(light: Float32Array, cols: number, levels: Uint8Array): void {
  const top = RAMP.length - 1;
  for (let index = 0; index < light.length; index += 1) {
    const scaled = Math.min(1, Math.max(0, light[index] ?? 0)) * top;
    const level = Math.floor(scaled);
    const x = index % cols;
    const y = (index - x) / cols;
    const threshold = THRESHOLDS[(y % SIDE) * SIDE + (x % SIDE)] ?? 0.5;
    levels[index] = scaled - level > threshold ? level + 1 : level;
  }
}

export function colorize(levels: Uint8Array, pixels: Uint32Array, colors = COLORS): void {
  for (let index = 0; index < levels.length; index += 1) {
    pixels[index] = colors[levels[index] ?? 0] ?? 0;
  }
}
