import { Field, outside } from "../field";
import { between } from "../random";
import { stars } from "../shapes";
import type { SceneBuilder, SceneFrame, SceneSetup } from "./types";

export const horizon: SceneBuilder = (setup) => {
  const { cols, rows, focus } = setup;
  const unit = Math.min(rows / 100, cols / 100);
  const center = cols * focus;
  const shore = Math.round(rows * 0.62);
  const half = 27 * unit;
  const screen = { top: shore - 37 * unit, bottom: shore - 3 * unit };
  return shoreline(setup, { unit, center, shore, half, screen });
};

type Layout = {
  unit: number;
  center: number;
  shore: number;
  half: number;
  screen: { top: number; bottom: number };
};

export function shoreline(
  { cols, rows, random }: SceneSetup,
  { unit, center, shore, half, screen }: Layout,
  drawComputer?: (field: Field) => void,
): SceneFrame {
  const phase = random() * 10;
  const above = new Field(cols, rows);

  above.shade((x, y) => {
    const haze = 0.16 * Math.exp(-(shore - y) / (12 * unit));
    const distance = Math.hypot(
      outside(x, center - half, center + half),
      outside(y, screen.top, screen.bottom),
    );
    return 0.002 + haze + 0.4 * Math.exp(-distance / (15 * unit));
  });
  stars(above, random, shore - 10 * unit, Math.round((cols * shore) / 210));
  const hills = Array.from({ length: 3 }, () => ({
    width: between(random, 14, 34) * unit,
    height: between(random, 2, 5) * unit,
    phase: random() * 7,
  }));
  above.shadeBox(0, shore - 12 * unit, cols, shore, (x, y, light) => {
    const rise = hills.reduce(
      (sum, hill) => sum + hill.height * (0.5 + 0.5 * Math.sin(x / hill.width + hill.phase)),
      0,
    );
    const clearing = Math.min(1, outside(x, center - half, center + half) / (24 * unit));
    return shore - y < rise * clearing ? 0.02 : light;
  });
  const bezel = Math.max(1, 1.6 * unit);
  const base = drawComputer ? screen.bottom + bezel : shore;
  above.box(center - half - bezel, screen.top - bezel, center + half + bezel, base, 0.02);
  above.shadeBox(center - half, screen.top, center + half, screen.bottom, (_x, y) => {
    return 0.98 - (0.3 * (y - screen.top)) / (screen.bottom - screen.top);
  });
  const door = { left: center + between(random, -13, -5) * unit, top: screen.top + 9 * unit };
  above.box(door.left, door.top, door.left + 20 * unit, door.top + 15 * unit, 0.42);
  above.box(door.left, door.top, door.left + 20 * unit, door.top + 2.6 * unit, 0.12);
  drawComputer?.(above);

  return (field, seconds) => {
    field.copyFrom(above);
    field.shadeBox(0, shore, cols, rows, (x, y) => {
      const depth = (y - shore) / unit;
      const ripple =
        Math.sin(depth * 1.9 - seconds * 1.1 + phase) +
        Math.sin(depth * 0.8 + x / unit / 9 + seconds * 0.6);
      const sampleX = Math.round(x + ripple * (0.5 + depth * 0.12) * unit);
      const sampleY = Math.round(shore - 1 - (y - shore) * 1.15);
      const inside = sampleX >= 0 && sampleX < cols && sampleY >= 0;
      const mirrored = inside ? (above.light[sampleY * cols + sampleX] ?? 0) : 0;
      const gap = Math.sin(
        depth * 2.6 + Math.sin(x / unit / 13 + seconds * 0.5) * 1.6 - seconds * 0.8,
      );
      return mirrored * (0.8 - depth * 0.011) * (0.62 + 0.38 * gap) + 0.004;
    });
    const sweep = screen.top + ((seconds * 0.12) % 1) * (screen.bottom - screen.top);
    field.shadeBox(center - half, sweep, center + half, sweep + 2 * unit, (_x, _y, light) =>
      Math.min(1, light + 0.16),
    );
  };
}
