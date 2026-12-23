import { describe, expect, test } from "bun:test";
import { encodeTimingBits, type TimingCode } from "@dididesk/protocol";
import { latencyMs } from "./clock.ts";
import { Recorder } from "./recorder.ts";
import { spread } from "./report.ts";

const START = 1_800_000_000_000;

function syntheticRow(code: TimingCode): Uint8ClampedArray {
  return new Uint8ClampedArray(
    encodeTimingBits(code).flatMap((white, cell) => {
      const shade = (white ? 215 : 40) + (cell % 3) * 10;
      return [shade, shade, shade, 255];
    }),
  );
}

function show(recorder: Recorder, frame: number, delay: number, presentedFrames: number) {
  const capturedAt = START + frame * 16;
  recorder.add({
    pixels: syntheticRow({ frame, capturedAt: capturedAt >>> 0 }),
    width: 1920,
    height: 1080,
    displayedAt: capturedAt + delay,
    presentedFrames,
    costMs: 0.2,
  });
}

describe("latency probe", () => {
  test("recovers a known delay from synthetic frames", () => {
    const recorder = new Recorder();
    for (let frame = 0; frame < 100; frame += 1) {
      show(recorder, frame, frame < 90 ? 30 : 70, frame + 1);
    }
    const report = recorder.report();
    expect(report.latency).toEqual({ median: 30, p95: 70, max: 70 });
    expect(report.frames).toBe(100);
    expect(report.scheduled).toBe(99);
    expect(report.painted).toBe(99);
    expect(report.repeated).toBe(0);
    expect(report.invalid).toBe(0);
    expect(report.missedCallbacks).toBe(0);
    expect(report.paintedFps).toBeCloseTo(99 / ((99 * 16 + 40) / 1000), 5);
  });

  test("counts scheduled, painted, repeated and missed frames apart", () => {
    const recorder = new Recorder();
    show(recorder, 10, 20, 1);
    show(recorder, 10, 36, 2);
    show(recorder, 14, 20, 5);
    const report = recorder.report();
    expect(report.frames).toBe(2);
    expect(report.repeated).toBe(1);
    expect(report.scheduled).toBe(4);
    expect(report.painted).toBe(4);
    expect(report.missedCallbacks).toBe(2);
    expect(report.latency.max).toBe(20);
  });

  test("reports the smallest picture it measured, not the last one", () => {
    const recorder = new Recorder();
    for (const [frame, width] of [1920, 1632, 1920].entries()) {
      recorder.add({
        pixels: syntheticRow({ frame, capturedAt: 0 }),
        width,
        height: (width * 9) / 16,
        displayedAt: START,
        presentedFrames: frame + 1,
        costMs: 0,
      });
    }
    expect(recorder.report()).toMatchObject({ width: 1632, height: 918 });
  });

  test("rejects a row whose checksum does not match", () => {
    const recorder = new Recorder();
    const pixels = syntheticRow({ frame: 7, capturedAt: 1234 });
    pixels.set([255, 255, 255, 255], 8 * 4);
    pixels.set([255, 255, 255, 255], 0);
    pixels.set([0, 0, 0, 255], 4);
    recorder.add({
      pixels,
      width: 1920,
      height: 1080,
      displayedAt: START,
      presentedFrames: 1,
      costMs: 0,
    });
    expect(recorder.report().invalid).toBe(1);
    expect(recorder.report().frames).toBe(0);
  });

  test("measures across the 32 bit millisecond wrap", () => {
    expect(latencyMs(0xffff_fff0, 3 * 2 ** 32 + 9)).toBe(25);
    expect(latencyMs(10, 5 * 2 ** 32 + 4)).toBe(-6);
  });

  test("uses nearest rank percentiles", () => {
    const values = Array.from({ length: 20 }, (_, index) => 20 - index);
    expect(spread(values)).toEqual({ median: 10, p95: 19, max: 20 });
  });
});
