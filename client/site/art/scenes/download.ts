import type { Scene } from "../dither.ts";
import { boxDistance, noise, smoothstep } from "../shapes.ts";

function sky(x: number, y: number) {
  const glow = Math.exp(-((x / 63) ** 2 + ((y - 78) / 41) ** 2));
  const ridge = Math.abs(x) * 0.31 + 4 * Math.sin(x / 6) + 3 * Math.cos(x / 3) + noise(x, 2);
  if (y > 99 - ridge) return 0.05 * glow;
  if (y > 83 - ridge * 0.7 + 6 * Math.sin(x / 12)) return 0.22 * glow;
  let light = glow * 0.78;
  if (noise(x, y) < 0.009) light += noise(y, x) ** 2 * 0.8;
  for (const [cx, cy, size] of sparkles) {
    const distance = Math.abs(cx - x) + Math.abs(cy - y);
    if (distance <= size && (x === cx || y === cy)) return 1 - distance * 0.18;
  }
  const trail = x + 81;
  if (trail >= 0 && trail < 20 && y === 42 - Math.floor(trail / 2)) light += 1 - trail / 20;
  return light;
}

const sparkles = [
  [-92, 54, 1],
  [-57, 27, 2],
  [-43, 55, 1],
  [28, 12, 1],
  [53, 45, 2],
  [77, 27, 1],
  [89, 57, 1],
] as const;

function computer(x: number, y: number) {
  const side = Math.max(0, x - 23);
  const top = Math.max(0, 26 - y);
  const depth = Math.max(side / 17, top / 7);
  const u = x - Math.round(depth * 17);
  const v = y + Math.round(depth * 7);
  const outline = boxDistance(u, v, -2, 56, 26, 31, 3);
  if (outline > 0 || depth > 1) {
    if (y > 78 && y <= 91 && x >= -25 && x < 23) return y === 91 ? 0.12 : 0.32;
    return null;
  }
  if (depth >= 1 || (depth > 0 && outline === 0)) return 0.09;
  if (side > 0) {
    if (x > 27 && x < 39 && x % 2 && v > 34 && v < 47) return 0.12;
    return x === 39 ? 0.72 : 0.36 + 0.09 * depth - (v - 26) / 450;
  }
  if (top > 0) return depth > 0.8 ? 1 : 0.81;
  if (outline > -1) return 0.23;
  if (outline > -2) return y > 81 || x > 20 ? 0.52 : 1;
  const screen = boxDistance(x, y, -2, 49, 19, 15, 4);
  if (screen <= 0) {
    const dx = Math.abs(x + 2);
    const arrow = (dx <= 2 && y >= 40 && y <= 50) || (y >= 48 && dx <= 56 - y);
    if (arrow || (dx <= 9 && y >= 58 && y <= 59)) return 1;
    return 0.2 + 0.41 * Math.exp(-((dx / 11) ** 2 + ((y - 50) / 11) ** 2)) + (y % 2 ? 0.05 : 0);
  }
  if (screen <= 2) return 0.03;
  if (screen <= 4) return y < 49 ? 0.42 : 0.95;
  if (x >= 0 && x <= 17 && y >= 75 && y < 78) return y === 77 ? 0.94 : 0.14;
  if (x >= -22 && x <= -18 && y >= 74 && y <= 78) return x === -22 ? 0.98 : 0.45;
  return 0.91 - (y - 26) * 0.003;
}

function desktop(x: number, y: number) {
  const keyX = x + (y - 93) * 2;
  if (y >= 93 && y <= 100 && keyX >= -29 && keyX < 24) {
    if (y === 93 || y === 100) return 0.23;
    if (y === 99) return 0.55;
    if (y % 2 === 0) return 0.94;
    return keyX % 4 && (y < 97 || Math.abs(x + 12) > 10) ? 0.46 : 0.74;
  }
  if (boxDistance(x, y, 32, 97, 6, 3, 2) <= 0) return y < 98 ? 0.9 : 0.39;
  if (y < 95 && y > 84 && Math.abs(Math.hypot(x - 35, (y - 91) * 2) - 9) < 0.7) return 0.6;
  const light = Math.exp(-((x / 61) ** 2 + ((y - 90) / 16) ** 2));
  const shadow = Math.abs(x) < 31 && y < 98 ? 0.09 : 0.74;
  return light * shadow * (0.65 + 0.35 * noise(y, Math.floor(x / 7)));
}

export const download: Scene = {
  width: 264,
  height: 120,
  light(column, y) {
    const x = column - 132;
    const light = computer(x, y) ?? (y < 87 ? sky(x, y) : desktop(x, y));
    return (
      light *
      (1 - smoothstep(73, 127, Math.abs(x))) *
      smoothstep(0, 11, y) *
      (1 - smoothstep(103, 117, y))
    );
  },
};
