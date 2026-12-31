import { Field } from "./field";
import { colorize, quantize, toPixels } from "./quantize";
import { createRandom } from "./random";
import type { Seed } from "./random";
import { SCENES } from "./scenes";
import type { DitherScene } from "./scenes";

export type DitherOptions = {
  scene: DitherScene;
  seed: Seed;
  cols: number;
  rows: number;
  focus?: number | undefined;
  ramp?: readonly string[] | undefined;
};

export type Dither = {
  levels: (seconds: number) => Uint8Array;
  pixels: (seconds: number) => Uint32Array<ArrayBuffer>;
};

export function createDither({
  scene,
  seed,
  cols,
  rows,
  focus = 0.5,
  ramp,
}: DitherOptions): Dither {
  const colors = ramp && toPixels(ramp);
  const field = new Field(cols, rows);
  const levels = new Uint8Array(cols * rows);
  const pixels = new Uint32Array(cols * rows);
  const paint = SCENES[scene]({ cols, rows, focus, random: createRandom(seed) });

  const draw = (seconds: number) => {
    paint(field, seconds);
    quantize(field.light, cols, levels);
    return levels;
  };

  return {
    levels: draw,
    pixels: (seconds) => {
      colorize(draw(seconds), pixels, colors);
      return pixels;
    },
  };
}
