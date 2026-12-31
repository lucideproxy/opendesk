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
  { decodeMs: 19 },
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

test("only probes 120 on a fast display with headroom, backs off if the source cannot keep up", () => {
  expect(limits(samples(30, {})).maxFps).toBe(60);
  expect(limits(samples(30, { encodeMs: 8 }, initialQuality(), true)).maxFps).toBe(60);
  const probe = samples(16, {}, initialQuality(), true);
  expect(limits(probe).maxFps).toBe(120);
  expect(limits(samples(15, { fps: 119 }, probe, true)).maxFps).toBe(120);
  expect(limits(samples(50, {}, probe, true)).maxFps).toBe(60);
});
