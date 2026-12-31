import type { Field } from "../field";
import type { SceneBuilder } from "./types";
import { shoreline } from "./horizon";

type Body = "laptop" | "desktop" | "all-in-one" | "mini" | "studio";

type Screen = { left: number; right: number; top: number; bottom: number };

function wallpaper(field: Field, body: Body, { left, right, top, bottom }: Screen) {
  if (body === "laptop") return;
  field.shadeBox(left, top, right, bottom, (x, y) => {
    const u = (x + 0.5 - left) / (right - left);
    const v = (y + 0.5 - top) / (bottom - top);
    switch (body) {
      case "desktop": {
        const pane = u > 0.28 && u < 0.82 && v > 0.19 && v < 0.78;
        if (pane) return v < 0.27 ? 0.22 : 0.98;
        return u > 0.16 && u < 0.69 && v > 0.34 && v < 0.88 ? 0.33 : 0.83 - v * 0.21;
      }
      case "mini": {
        const hill = Math.min(0.4 + Math.abs(u - 0.72), 0.62 + Math.abs(u - 0.23));
        if (v > hill) return 0.61 - 0.31 * u;
        return Math.hypot((u - 0.33) * 1.8, v - 0.36) < 0.19 ? 1 : 0.64 + v * 0.36;
      }
      case "studio":
        return 0.68 + 0.29 * Math.cos(12 * v - 3 * Math.cos(u * 4 + v));
      case "all-in-one": {
        const radius = Math.hypot(u - 0.75, (v - 1) * 0.56);
        return radius < 0.37 ? 0.96 : radius < 0.52 ? 0.46 : 0.9 - 0.26 * v;
      }
    }
  });
}

function drawCase(field: Field, body: Body, screen: Screen, floor: number, unit: number) {
  const { left, right, top, bottom } = screen;
  const center = (left + right) / 2;
  const edge = Math.max(1, Math.round(unit * 1.6));
  const box = (x: number, y: number, width: number, height: number, light: number) =>
    field.box(x, y, x + width * unit, y + height * unit, light);

  if (body === "laptop") {
    field.box(left - edge, bottom, right + edge, floor, 0.02);
    field.box(left - 7 * unit, floor - 2 * edge, right + 7 * unit, floor - edge, 0.91);
    field.box(left - 5 * unit, floor - edge, right + 5 * unit, floor, 0.32);
    field.box(center - 5 * unit, floor - 2 * edge, center + 5 * unit, floor - edge, 0.4);
    return;
  }

  field.box(center - 3 * unit, bottom, center + 3 * unit, floor, 0.48);
  field.box(center - 11 * unit, floor - edge, center + 11 * unit, floor, 0.82);
  if (body === "all-in-one") {
    field.box(left - edge, top - edge, right + edge, bottom + unit * 6, 0.92);
    field.box(left - edge, bottom, right + edge, bottom + unit * 6, 0.58);
    field.box(center, top - edge, center + 1, top, 0.15);
    return;
  }

  const x = right + 6 * unit;
  if (body === "desktop") {
    const y = floor - 42 * unit;
    box(x, y, 16, 42, 0.77);
    field.box(x + edge, y + edge, x + 16 * unit - edge, floor, 0.15);
    box(x + 4 * unit, y + 5 * unit, 8, 1.6, 0.7);
    field.dot(x + 8 * unit, y + 12 * unit, 1);
    for (let row = 0; row < 3; row++) {
      box(x + 4 * unit, y + (29 + 3 * row) * unit, 8, 1.2, 0.48);
    }
    return;
  }

  const height = body === "mini" ? 7 : 16;
  const y = floor - height * unit;
  box(x, y, 24, height, 0.6);
  box(x + edge, y - edge, 21, 2, 0.95);
  box(x + 3 * unit, floor - 4 * unit, 3, 1.6, 0.02);
  box(x + 8 * unit, floor - 4 * unit, 3, 1.6, 0.02);
  field.dot(x + 20 * unit, floor - 3 * unit, 1);
}

export function computer(body: Body): SceneBuilder {
  return (setup) => {
    const { cols, rows, focus } = setup;
    const unit = Math.min(rows / 100, cols / 108);
    const shore = Math.round(rows * 0.66);
    const center = cols * focus;
    const offset = body === "desktop" ? 11 : body === "mini" || body === "studio" ? 15 : 0;
    const half = (body === "laptop" ? 30 : 32) * unit;
    const bottom = shore - (body === "laptop" ? 5 : body === "all-in-one" ? 15 : 12) * unit;
    const screen = { top: bottom - 36 * unit, bottom };
    const middle = center - offset * unit;
    return shoreline(setup, { unit, shore, center: middle, half, screen }, (field) => {
      const bounds = { ...screen, left: middle - half, right: middle + half };
      drawCase(field, body, bounds, shore, unit);
      wallpaper(field, body, bounds);
    });
  };
}
