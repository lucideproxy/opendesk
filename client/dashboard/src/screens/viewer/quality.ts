import type { StreamSettings } from "@dididesk/react";

export const QUALITIES = {
  best: { label: "Best quality", settings: { maxKbps: 20_000, maxFps: 60 } },
  balanced: { label: "Balanced", settings: { maxKbps: 8000, maxFps: 60 } },
  saver: { label: "Low data", settings: { maxKbps: 2000, maxFps: 30 } },
} satisfies Record<string, { label: string; settings: StreamSettings }>;

export type Quality = keyof typeof QUALITIES;

export function isQuality(value: string): value is Quality {
  return Object.hasOwn(QUALITIES, value);
}
