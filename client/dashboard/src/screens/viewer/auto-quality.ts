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
  fastRetry: number;
  fastDelay: number;
  probe: number;
  backoff: number;
};

export function initialQuality(): AutoQuality {
  return {
    level: INITIAL_LEVEL,
    baseline: null,
    slow: 0,
    clear: 0,
    retry: 0,
    fastRetry: 0,
    fastDelay: 60,
    probe: 0,
    backoff: 0,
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
  const sent = Math.min(sample.sentFps ?? sample.fps, maxFps);
  const fallingBehind = sample.fps < sent * 0.9;
  const capped = level === FAST_LEVEL && (!highRefresh || sample.fps < 75);
  const overloaded =
    active &&
    (drops > 0.06 ||
      (sample.encodeMs ?? 0) > 950 / maxFps ||
      (fallingBehind && busyMs > 950 / maxFps));
  const congested = (active && loss > 0.025) || buffer > 45 || (delay > 60 && buffer > 15);
  const strained = overloaded || congested;
  const nextFps = LEVELS[level + 1]?.maxFps ?? maxFps;
  const headroom = active
    ? !fallingBehind && loss < 0.005 && drops < 0.01 && busyMs < 750 / nextFps
    : level < INITIAL_LEVEL;
  const comfortable = headroom && rtt !== null && delay < 20 && buffer < 18;
  const slow = strained || capped ? previous.slow + 1 : 0;
  const clear = comfortable ? previous.clear + 1 : 0;
  const next = {
    ...previous,
    baseline: rtt === null || reference === null ? reference : Math.min(rtt, reference + 0.5),
    slow,
    clear,
    retry: Math.max(0, previous.retry - 1),
    fastRetry: Math.max(0, previous.fastRetry - 1),
    probe: Math.max(0, previous.probe - 1),
    backoff: previous.probe === 1 ? 0 : previous.backoff,
  };
  if (slow >= (strained || !highRefresh ? SLOW_SAMPLES : CLEAR_SAMPLES)) {
    const backoff = previous.probe > 0 ? Math.min(120, Math.max(24, previous.backoff * 2)) : 0;
    return {
      ...next,
      level: Math.max(0, level - 1),
      slow: 0,
      clear: 0,
      retry: Math.max(12, backoff),
      fastRetry: level === FAST_LEVEL ? previous.fastDelay : next.fastRetry,
      fastDelay: capped ? Math.min(600, previous.fastDelay * 2) : previous.fastDelay,
      probe: 0,
      backoff,
    };
  }
  if (next.retry > 0 || clear < CLEAR_SAMPLES || level === FAST_LEVEL) return next;
  if (
    level + 1 === FAST_LEVEL &&
    (!highRefresh ||
      next.fastRetry > 0 ||
      sample.width * sample.height > 1920 * 1080 ||
      sample.width <= 0 ||
      sample.height <= 0 ||
      busyMs > 6 ||
      sample.fps < 55 ||
      rtt === null ||
      rtt > 50)
  )
    return next;
  return { ...next, level: level + 1, clear: 0, probe: CLEAR_SAMPLES };
}
