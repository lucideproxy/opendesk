import type { SessionStats, StreamSettings } from "@opendesk/react";

type Size = { width: number; height: number };

const STANDARD_SIZES: readonly Size[] = [
  [3840, 2160],
  [2560, 1600],
  [3440, 1440],
  [2560, 1440],
  [2048, 1536],
  [2160, 1440],
  [2560, 1080],
  [1920, 1440],
  [1920, 1280],
  [1920, 1200],
  [1920, 1080],
  [1600, 1200],
  [1680, 1050],
  [1280, 1024],
  [1600, 900],
  [1440, 960],
  [1440, 900],
  [1280, 960],
  [1280, 800],
  [1280, 720],
].map(([width = 0, height = 0]) => ({ width, height }));

const LARGEST_AREA = 3840 * 2160;
const SMALLEST_AREA = 1632 * 918;
const HOST_AREAS = [
  LARGEST_AREA,
  3136 * 1764,
  LARGEST_AREA / 2,
  2304 * 1296,
  1920 * 1080,
  SMALLEST_AREA,
];
const PIXELS_PER_SECOND = LARGEST_AREA * 30;
const SAME_SHAPE = 0.01;
const LEAST_KEPT = 0.65;
const ODD_SAMPLES = 3;
const FIRST_WAIT = 30;
const LONGEST_WAIT = 600;
const TRIAL_SAMPLES = 60;

export type StandardSize = {
  cap: Size | null;
  odd: number;
  wait: number;
  backoff: number;
  trial: number;
};

export function initialSize(): StandardSize {
  return { cap: null, odd: 0, wait: 0, backoff: FIRST_WAIT, trial: 0 };
}

export function sizeLimits({ cap }: StandardSize, settings: StreamSettings): StreamSettings {
  if (!cap) return settings;
  return {
    ...settings,
    maxWidth: Math.min(cap.width, settings.maxWidth ?? cap.width),
    maxHeight: Math.min(cap.height, settings.maxHeight ?? cap.height),
  };
}

function area({ width, height }: Size): number {
  return width * height;
}

function landscape({ width, height }: Size): Size {
  return { width: Math.max(width, height), height: Math.min(width, height) };
}

function touches(size: Size, box: Size): boolean {
  const { width, height } = landscape(size);
  return (
    (width === box.width && height <= box.height) || (height === box.height && width <= box.width)
  );
}

function filled(size: Size, box: Size): number {
  const { width, height } = landscape(size);
  return area(size) * Math.min(box.width / width, box.height / height) ** 2;
}

function hasShapeOf(size: Size, box: Size): boolean {
  const { width, height } = landscape(size);
  return Math.abs((width * box.height) / (height * box.width) - 1) < SAME_SHAPE;
}

function suits(size: Size, box: Size): boolean {
  const ratio = box.width / box.height;
  return hasShapeOf(size, box) || ratio === 16 / 9 || ratio === 16 / 10;
}

function isStandard(size: Size): boolean {
  return STANDARD_SIZES.some((box) => suits(size, box) && touches(size, box));
}

function largestWithin(size: Size, limit: number): Size | null {
  const fitting = STANDARD_SIZES.filter((box) => {
    const pixels = filled(size, box);
    return suits(size, box) && pixels <= limit && pixels >= limit * LEAST_KEPT;
  }).toSorted((a, b) => filled(size, b) - filled(size, a));
  return fitting.find((box) => hasShapeOf(size, box)) ?? fitting[0] ?? null;
}

function isShrunkByArea({ width, height }: Size): boolean {
  return HOST_AREAS.some((limit) => width * height <= limit && (width + 2) * (height + 2) > limit);
}

function largestFor(size: Size, maxFps: number): Size | null {
  const limit = HOST_AREAS.find((candidate) => candidate * maxFps <= PIXELS_PER_SECOND);
  return largestWithin(size, limit ?? SMALLEST_AREA);
}

function largerSize({ cap }: StandardSize, size: Size, maxFps: number): Size | null {
  if (!cap || !touches(size, cap)) return null;
  const largest = largestFor(size, maxFps);
  return largest && filled(size, largest) > area(size) * 1.01 ? largest : null;
}

export function canGrow(state: StandardSize, sample: SessionStats, maxFps: number): boolean {
  return largerSize(state, sample, maxFps) !== null;
}

export function adaptSize(
  previous: StandardSize,
  sample: SessionStats,
  maxFps: number,
): StandardSize {
  if (!(sample.width > 0 && sample.height > 0)) return previous;
  if (isShrunkByArea(sample) && !isStandard(sample)) {
    const odd = previous.odd + 1;
    if (odd < ODD_SAMPLES) return { ...previous, odd };
    const cap = largestWithin(sample, area(sample));
    if (!cap || cap === previous.cap) return { ...previous, odd: 0 };
    const backoff = previous.trial > 0 ? Math.min(LONGEST_WAIT, previous.backoff * 2) : FIRST_WAIT;
    return { cap, odd: 0, wait: backoff, backoff, trial: 0 };
  }
  const settled = { ...previous, odd: 0, trial: Math.max(0, previous.trial - 1) };
  const larger = largerSize(previous, sample, maxFps);
  if (!larger) return settled;
  const healthy = (sample.packetLossRate ?? 0) < 0.005 && (sample.frameDropRate ?? 0) < 0.01;
  const wait = healthy ? Math.max(0, previous.wait - 1) : previous.wait;
  if (wait > 0) return { ...settled, wait };
  return { ...settled, cap: larger, wait: previous.backoff, trial: TRIAL_SAMPLES };
}
