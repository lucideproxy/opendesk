import { useEffect, useRef } from "react";
import type { ComponentProps } from "react";
import { classNames } from "../lib/class-names";
import { useElementSize } from "../lib/use-element-size";
import { STILL_SECONDS, playWhileVisible } from "./playback";
import type { Seed } from "./random";
import type { DitherScene } from "./scenes";
import { attachDither, fitGrid } from "./surface";

export type DitherCanvasProps = Omit<ComponentProps<"div">, "children"> & {
  scene: DitherScene;
  seed?: Seed | undefined;
  cell?: number | undefined;
  focus?: number | undefined;
  still?: boolean | undefined;
  label?: string | undefined;
};

export function DitherCanvas({
  scene,
  seed = "dididesk",
  cell = 3,
  focus = 0.5,
  still = false,
  label,
  className,
  ...rest
}: DitherCanvasProps) {
  const frameRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const { width, height, ratio } = useElementSize(frameRef);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || width === 0 || height === 0) return;
    const grid = fitGrid(width, height, cell, ratio);
    const draw = attachDither(canvas, grid.cell, {
      scene,
      seed,
      focus,
      cols: grid.cols,
      rows: grid.rows,
    });
    if (!draw) return;
    if (still) {
      draw(STILL_SECONDS);
      return;
    }
    return playWhileVisible(canvas, draw);
  }, [scene, seed, cell, focus, still, width, height, ratio]);

  return (
    <div
      {...rest}
      ref={frameRef}
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
      className={classNames("ui-dither", className)}
    >
      <canvas ref={canvasRef} />
    </div>
  );
}
