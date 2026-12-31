import type { SessionStats, StreamSettings } from "@opendesk/react";

const LEVELS = [
  { maxWidth: 1280, maxHeight: 720, maxFps: 30, maxKbps: 2_000 },
  { maxWidth: 1920, maxHeight: 1080, maxFps: 30, maxKbps: 5_000 },
  { maxWidth: 1920, maxHeight: 1080, maxFps: 60, maxKbps: 10_000 },
  { maxFps: 60, maxKbps: 20_000 },
  { maxFps: 60, maxKbps: 35_000 },
  { maxFps: 120, maxKbps: 50_000 },
] as const satisfies readonly StreamSettings[];

const INITIAL_LEVEL = 3;
const FAST_LEVEL = LEVELS.length - 1;
const SLOW_SAMPLES = 2;
const CLEAR_SAMPLES = 8;

export type AutoQuality = {
  level: number;
  baseline: number | null;
  slow: number;
  clear: number;
  retry: number;
  fastUnavailable: boolean;
};

export function initialQuality(): AutoQuality {
  return {
    level: INITIAL_LEVEL,
    baseline: null,
    slow: 0,
    clear: 0,
    retry: 0,
    fastUnavailable: false,
  };
}

export function limits(quality: AutoQuality) {
  return LEVELS[quality.level] ?? LEVELS[INITIAL_LEVEL];
}

export function adaptQuality(
  previous: AutoQuality,
  sample: SessionStats,
  highRefresh: boolean,
): AutoQuality {
  const { level, baseline } = previous;
  const { maxFps } = limits(previous);
  const rtt = sample.roundTripMs;
  const reference = baseline ?? rtt;
  const delay = rtt !== null && reference !== null ? rtt - reference : 0;
  const buffer = sample.jitterBufferMs ?? 0;
  const loss = sample.packetLossRate ?? 0;
  const drops = sample.frameDropRate ?? 0;
  const busyMs = Math.max(sample.encodeMs ?? 0, sample.decodeMs ?? 0);
  const active = Math.max(sample.sentFps ?? 0, sample.fps) >= 12;
  const capped = level === FAST_LEVEL && (!highRefresh || (active && sample.fps < 75));
  const overloaded = active && (busyMs > 950 / maxFps || drops > 0.06);
  const congested = loss > 0.025 || buffer > 45 || (delay > 60 && buffer > 15);
  const strained = capped || overloaded || congested;
  const comfortable =
    active &&
    sample.fps >= maxFps * 0.8 &&
    rtt !== null &&
    delay < 20 &&
    buffer < 18 &&
    loss < 0.005 &&
    drops < 0.01 &&
    busyMs < 650 / maxFps;
  const slow = strained ? previous.slow + 1 : 0;
  const clear = comfortable ? previous.clear + 1 : 0;
  const next = {
    ...previous,
    baseline: rtt === null || reference === null ? reference : Math.min(rtt, reference + 0.5),
    slow,
    clear,
    retry: Math.max(0, previous.retry - 1),
  };
  if (slow >= SLOW_SAMPLES) {
    return {
      ...next,
      level: Math.max(0, level - 1),
      slow: 0,
      clear: 0,
      retry: 12,
      fastUnavailable: previous.fastUnavailable || capped,
    };
  }
  if (next.retry > 0 || clear < CLEAR_SAMPLES || level === FAST_LEVEL) return next;
  if (
    level + 1 === FAST_LEVEL &&
    (!highRefresh ||
      previous.fastUnavailable ||
      busyMs > 6 ||
      sample.fps < 55 ||
      rtt === null ||
      rtt > 50)
  )
    return next;
  return { ...next, level: level + 1, clear: 0 };
}
