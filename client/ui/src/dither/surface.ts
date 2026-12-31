import { createDither } from "./engine";
import type { DitherOptions } from "./engine";
import { RAMP } from "./quantize";

export type Grid = { cols: number; rows: number; cell: number };

export function fitGrid(width: number, height: number, cell: number, ratio: number): Grid {
  const crisp = Math.max(1, Math.round(cell * ratio)) / ratio;
  return {
    cols: Math.max(1, Math.ceil(width / crisp)),
    rows: Math.max(1, Math.ceil(height / crisp)),
    cell: crisp,
  };
}

function readRamp(element: HTMLElement): string[] {
  const style = getComputedStyle(element);
  return RAMP.map(
    (standard, level) => style.getPropertyValue(`--dither-${level}`).trim() || standard,
  );
}

export function attachDither(
  canvas: HTMLCanvasElement,
  cell: number,
  options: DitherOptions,
): ((seconds: number) => void) | null {
  const { cols, rows } = options;
  const context = canvas.getContext("2d");
  if (!context) return null;
  canvas.width = cols;
  canvas.height = rows;
  canvas.style.width = `${cols * cell}px`;
  canvas.style.height = `${rows * cell}px`;
  const dither = createDither({ ramp: readRamp(canvas), ...options });
  const image = context.createImageData(cols, rows);
  return (seconds) => {
    const pixels = dither.pixels(seconds);
    image.data.set(new Uint8ClampedArray(pixels.buffer));
    context.putImageData(image, 0, 0);
  };
}
