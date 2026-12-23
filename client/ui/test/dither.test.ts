import { describe, expect, test } from "bun:test";
import { createDither } from "../src/dither/engine";
import { RAMP, quantize } from "../src/dither/quantize";
import { SCENES } from "../src/dither/scenes";
import type { DitherScene } from "../src/dither/scenes";
import { fitGrid } from "../src/dither/surface";

const NAMES = Object.keys(SCENES) as DitherScene[];
const MOVING = NAMES.filter((name) => name !== "machine");

function frame(scene: DitherScene, seed: string, seconds = 5, cols = 160, rows = 100): string {
  const { levels } = createDither({ scene, seed, cols, rows });
  return Bun.hash(levels(seconds)).toString(16);
}

describe("scenes", () => {
  test.each(NAMES)("%s draws the same picture for the same seed", (scene) => {
    expect(frame(scene, "mch_01")).toBe(frame(scene, "mch_01"));
    expect(frame(scene, "mch_01")).not.toBe(frame(scene, "mch_02"));
  });

  test.each(NAMES)("%s does not depend on the frames drawn before", (scene) => {
    const dither = createDither({ scene, seed: "a", cols: 90, rows: 60 });
    dither.levels(1);
    dither.levels(33);
    expect(Bun.hash(dither.levels(5)).toString(16)).toBe(frame(scene, "a", 5, 90, 60));
  });

  test.each(MOVING)("%s moves over time", (scene) => {
    expect(frame(scene, "a", 5)).not.toBe(frame(scene, "a", 7));
  });

  test("pictures stay the same between releases", () => {
    expect(
      Object.fromEntries(NAMES.map((name) => [name, frame(name, "dididesk")])),
    ).toMatchSnapshot();
  });

  test.each(NAMES)("%s has both dark and light at every shape", (scene) => {
    for (const [cols, rows] of [
      [470, 110],
      [120, 200],
      [22, 22],
    ] as const) {
      const levels = createDither({ scene, seed: "shape", cols, rows }).levels(5);
      expect(levels.includes(0)).toBe(true);
      expect(Math.max(...levels)).toBeGreaterThanOrEqual(RAMP.length - 2);
    }
  });

  test("machine thumbnails tell fifty computers apart", () => {
    const pictures = Array.from({ length: 50 }, (_, index) =>
      frame("machine", `mch_${index}`, 5, 22, 22),
    );
    expect(new Set(pictures).size).toBe(50);
  });
});

describe("ordered dithering", () => {
  test("mixes two neighbouring levels in proportion to the light", () => {
    const levels = new Uint8Array(64);
    quantize(new Float32Array(64).fill(2.25 / (RAMP.length - 1)), 8, levels);
    expect(levels.filter((level) => level === 3)).toHaveLength(16);
    expect(levels.filter((level) => level === 2)).toHaveLength(48);
  });

  test("clamps light that is out of range", () => {
    const levels = new Uint8Array(64);
    quantize(new Float32Array(64).fill(4), 8, levels);
    expect(levels.every((level) => level === RAMP.length - 1)).toBe(true);
    quantize(new Float32Array(64).fill(-1), 8, levels);
    expect(levels.every((level) => level === 0)).toBe(true);
  });
});

test("cells land on whole device pixels and cover the box", () => {
  for (const ratio of [1, 1.25, 1.5, 2, 3]) {
    const { cols, rows, cell } = fitGrid(361, 200, 3, ratio);
    expect(cell * ratio).toBeCloseTo(Math.round(cell * ratio), 9);
    expect(cols * cell).toBeGreaterThanOrEqual(361);
    expect(rows * cell).toBeGreaterThanOrEqual(200);
  }
});
