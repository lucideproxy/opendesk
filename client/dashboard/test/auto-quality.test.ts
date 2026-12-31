import { expect, test } from "bun:test";
import type { SessionStats } from "@opendesk/react";
import {
  adaptQuality,
  type AutoQuality,
  initialQuality,
  limits,
} from "../src/screens/viewer/auto-quality.ts";

const healthy: SessionStats = {
  route: "cloudflare",
  relayed: true,
  roundTripMs: 21,
  fps: 60,
  kbps: 497,
  packetsLost: 4,
  jitterBufferMs: 0.4,
  decodeMs: 2.6,
  encodeMs: 5,
  width: 2218,
  height: 1440,
};

function samples(
  count: number,
  changes: Partial<SessionStats>,
  start: AutoQuality = initialQuality(),
  fast = false,
) {
  let quality = start;
  for (let i = 0; i < count; i++) {
    quality = adaptQuality(quality, { ...healthy, ...changes }, fast);
  }
  return quality;
}

test("a still desktop, past losses and an isolated spike do not reduce quality", () => {
  const spike = samples(1, { jitterBufferMs: 90, packetLossRate: 0.12, encodeMs: 25 });
  const still = samples(50, { fps: 0, sentFps: 0, kbps: 0, encodeMs: 41 }, spike);
  expect(limits(still)).toEqual({ maxKbps: 20_000, maxFps: 60 });
  expect(limits(samples(4, {}, still))).toEqual(limits(still));
});

test.each([
  { packetLossRate: 0.04 },
  { frameDropRate: 0.1 },
  { roundTripMs: 109, jitterBufferMs: 25 },
  { jitterBufferMs: 60 },
  { encodeMs: 17 },
  { decodeMs: 19, fps: 39, sentFps: 60 },
])("sustained pressure backs off, then waits for headroom before recovery: %j", (signal) => {
  const initial = samples(1, {});
  const slow = samples(2, signal, initial);
  expect(limits(slow)).toMatchObject({ maxKbps: 10_000, maxHeight: 1080 });
  const held = samples(10, {}, slow);
  expect(held.level).toBe(slow.level);
  expect(limits(samples(2, {}, held))).toEqual(limits(initial));
});

test("keeps the host's resolution adaptation active even at the floor", () => {
  const strained = samples(25, { frameDropRate: 0.1 });
  expect(limits(strained)).toEqual({ maxKbps: 2000, maxFps: 30, maxWidth: 1280, maxHeight: 720 });
  expect(limits(samples(50, {}, strained))).toMatchObject({ maxKbps: 35_000, maxFps: 60 });
});

const hd = { width: 1920, height: 1080 };

test("only probes 120 on a fast display with headroom, backs off if the source cannot keep up", () => {
  expect(limits(samples(30, {})).maxFps).toBe(60);
  expect(limits(samples(30, { ...hd, encodeMs: 8 }, initialQuality(), true)).maxFps).toBe(60);
  const probe = samples(16, hd, initialQuality(), true);
  expect(limits(probe).maxFps).toBe(120);
  expect(limits(samples(15, { fps: 119 }, probe, true)).maxFps).toBe(120);
  expect(limits(samples(50, {}, probe, true)).maxFps).toBe(60);
});

test("a healthy low-motion stream recovers from the floor even at 20 fps", () => {
  const low = samples(6, { packetLossRate: 0.05 });
  expect(limits(low).maxKbps).toBe(2000);
  expect(limits(samples(180, { fps: 20, sentFps: 20 }, low)).maxKbps).toBe(35000);
  expect(limits(samples(180, { fps: 20, sentFps: 30 }, low)).maxKbps).toBe(2000);
});

test("a decoder that cannot handle 60 fps settles at 30 without oscillating", () => {
  const slow = { decodeMs: 18, fps: 30, sentFps: 30 };
  let quality = samples(4, { ...slow, sentFps: 60 });
  expect(limits(samples(90, { sentFps: 60, decodeMs: 18 })).maxFps).toBe(60);
  for (let i = 0; i < 90; i++) {
    quality = samples(1, slow, quality);
    expect(limits(quality).maxFps).toBe(30);
  }
});

test("a failed upgrade backs off for longer before probing again", () => {
  const slow = { frameDropRate: 0.11 };
  const retry = samples(2, slow, samples(8, {}));
  expect(retry.retry).toBe(24);
  expect(samples(2, slow, samples(24, {}, retry)).retry).toBe(48);
});

test("a short low-motion clip doesn't disable fast refresh and capped sources can retry", () => {
  const fast = samples(16, hd, initialQuality(), true);
  const clip = samples(2, { fps: 30, sentFps: 30 }, fast, true);
  expect(limits(clip).maxFps).toBe(120);
  const capped = samples(8, { fps: 60, sentFps: 60 }, clip, true);
  expect(limits(capped).maxFps).toBe(60);
  expect(limits(samples(55, hd, capped, true)).maxFps).toBe(60);
  expect(limits(samples(60, hd, capped, true)).maxFps).toBe(120);
});

test("a fast viewer keeps the detail of a larger desktop", () => {
  expect(limits(samples(100, {}, initialQuality(), true))).toEqual({ maxFps: 60, maxKbps: 35000 });
});

test("a lightly used desktop recovers after loss without needing sustained motion", () => {
  const slow = samples(6, { packetLossRate: 0.05 });
  const quiet = { fps: 1, sentFps: 1, encodeMs: 70, packetLossRate: 0.04 };
  expect(limits(samples(80, quiet, slow))).toEqual(limits(initialQuality()));
  expect(limits(samples(80, quiet))).toEqual(limits(initialQuality()));
  let quality = slow;
  for (let i = 0; i < 10; i++) quality = samples(1, quiet, samples(7, {}, quality));
  expect(limits(quality).maxKbps).toBeGreaterThanOrEqual(20000);
});
