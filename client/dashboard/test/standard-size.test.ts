import { expect, test } from "bun:test";
import type { SessionStats } from "@opendesk/react";
import {
  adaptSize,
  canGrow,
  initialSize,
  sizeLimits,
  type StandardSize,
} from "../src/screens/viewer/standard-size.ts";

type Size = { width: number; height: number };

const LARGEST = 3840 * 2160;
const FRAME_RATE_AREA = LARGEST / 2;
const FULL_HD_AREA = 1920 * 1080;
const shadow = { width: 2560, height: 1661 };
const healthy: SessionStats = {
  route: "cloudflare",
  relayed: true,
  roundTripMs: 18,
  fps: 60,
  kbps: 5000,
  packetsLost: 0,
  jitterBufferMs: 0.3,
  decodeMs: 1.4,
  encodeMs: 10,
  width: 0,
  height: 0,
};

function even(length: number): number {
  return Math.max(2, Math.floor((length + 1e-6) / 2) * 2);
}

function encoded(native: Size, state: StandardSize, area: number): Size {
  const { maxWidth, maxHeight } = sizeLimits(state, { maxWidth: 3840, maxHeight: 2160 });
  let limit = { width: maxWidth ?? 0, height: maxHeight ?? 0 };
  if (native.height > native.width) limit = { width: limit.height, height: limit.width };
  const scale = Math.min(
    1,
    limit.width / native.width,
    limit.height / native.height,
    Math.sqrt(area / (native.width * native.height)),
  );
  return { width: even(native.width * scale), height: even(native.height * scale) };
}

function watch(
  native: Size,
  area: number,
  samples: number,
  start = initialSize(),
  changes: Partial<SessionStats> = {},
) {
  let state = start;
  let size = encoded(native, state, area);
  let moves = 0;
  for (let i = 0; i < samples; i++) {
    state = adaptSize(state, { ...healthy, ...changes, ...size }, 60);
    const next = encoded(native, state, area);
    if (next.width !== size.width || next.height !== size.height) moves++;
    size = next;
  }
  return { state, size, moves };
}

test("turns the reported 1786 × 1158 picture into a 1080-line picture of the same shape", () => {
  expect(encoded(shadow, initialSize(), FULL_HD_AREA)).toEqual({ width: 1786, height: 1158 });
  expect(watch(shadow, FULL_HD_AREA, 2).moves).toBe(0);
  expect(watch(shadow, FULL_HD_AREA, 3).size).toEqual({ width: 1664, height: 1080 });
});

test.each([
  [{ width: 2560, height: 1600 }, FULL_HD_AREA, { width: 1680, height: 1050 }],
  [{ width: 2560, height: 1440 }, 1632 * 918, { width: 1600, height: 900 }],
  [{ width: 3840, height: 2160 }, FRAME_RATE_AREA, { width: 2560, height: 1440 }],
  [{ width: 2048, height: 1536 }, FULL_HD_AREA, { width: 1600, height: 1200 }],
  [{ width: 1600, height: 2560 }, FULL_HD_AREA, { width: 1050, height: 1680 }],
])("%j shrunk to %d pixels becomes %j", (native, area, want) => {
  expect(watch(native, area, 10).size).toEqual(want);
});

test.each([
  { width: 1512, height: 982 },
  { width: 1366, height: 768 },
  { width: 1920, height: 1200 },
  { width: 1280, height: 720 },
  { width: 1080, height: 1920 },
])("leaves a desktop that already fits at its own size: %j", (native) => {
  const { state, moves } = watch(native, FRAME_RATE_AREA, 100);
  expect(state.cap).toBeNull();
  expect(moves).toBe(0);
});

test("never keeps the picture distorted, enlarged or above the caller's limits", () => {
  const { state, size } = watch(shadow, FULL_HD_AREA, 10);
  expect(Math.abs(size.width / size.height - shadow.width / shadow.height)).toBeLessThan(0.003);
  expect(sizeLimits(state, { maxWidth: 1280, maxHeight: 720, maxFps: 30 })).toEqual({
    maxWidth: 1280,
    maxHeight: 720,
    maxFps: 30,
  });
  expect(sizeLimits(state, {})).toEqual({ maxWidth: 1920, maxHeight: 1080 });
});

test("returns to the largest standard size in one step once the host can send more", () => {
  const held = watch(shadow, FULL_HD_AREA, 10).state;
  const grown = watch(shadow, FRAME_RATE_AREA, 40, held);
  expect(grown.size).toEqual({ width: 2464, height: 1600 });
  expect(grown.moves).toBe(1);
  expect(watch(shadow, FRAME_RATE_AREA, 2000, grown.state).moves).toBe(0);
});

test("tries a larger picture less and less often while the host cannot send it", () => {
  const { moves, state } = watch(shadow, FULL_HD_AREA, 3600);
  expect(moves).toBeLessThan(20);
  expect(state.backoff).toBe(600);
});

test("does not try a larger picture while packets or frames are being lost", () => {
  const held = watch(shadow, FULL_HD_AREA, 3).state;
  expect(watch(shadow, FRAME_RATE_AREA, 500, held, { packetLossRate: 0.02 }).moves).toBe(0);
  expect(watch(shadow, FRAME_RATE_AREA, 500, held, { frameDropRate: 0.05 }).moves).toBe(0);
});

test("a passing size or a missing measurement changes nothing", () => {
  const odd = { ...healthy, width: 1786, height: 1158 };
  let state = initialSize();
  for (let i = 0; i < 20; i++) {
    state = adaptSize(adaptSize(state, odd, 60), { ...healthy, width: 2464, height: 1600 }, 60);
  }
  expect(state.cap).toBeNull();
  expect(adaptSize(state, healthy, 60)).toBe(state);
});

test("knows when the frame rate leaves no room for a larger picture", () => {
  const { state, size } = watch(shadow, FULL_HD_AREA, 3);
  expect(canGrow(state, { ...healthy, ...size }, 60)).toBe(true);
  expect(canGrow(state, { ...healthy, ...size }, 120)).toBe(false);
});
