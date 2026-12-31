import type { SessionStats, StreamSettings } from "@opendesk/react";
import { useState } from "react";
import { adaptQuality, initialQuality, limits } from "./auto-quality.ts";
import { adaptSize, canGrow, initialSize, sizeLimits } from "./standard-size.ts";
import { useHighRefresh } from "./use-high-refresh.ts";

type Option = { value: string; label: string; settings: StreamSettings };

export type StreamChoice = "mode" | "scale" | "resolution" | "frameRate" | "bitrate";
export type StreamChoices = Record<StreamChoice, string>;

const STORAGE_KEY = "opendesk.stream";

function size(label: string, maxWidth: number, maxHeight: number): Option {
  return { value: `${maxHeight}p`, label, settings: { maxWidth, maxHeight, keepSize: true } };
}

function frameRate(maxFps: number): Option {
  return { value: String(maxFps), label: `${maxFps} fps`, settings: { maxFps } };
}

function bitrate(megabits: number): Option {
  return {
    value: String(megabits),
    label: `${megabits} Mbps`,
    settings: { maxKbps: megabits * 1000 },
  };
}

export const STREAM_OPTIONS: Record<StreamChoice, readonly Option[]> = {
  mode: [
    { value: "auto", label: "Auto", settings: {} },
    { value: "manual", label: "Manual", settings: {} },
  ],
  scale: [
    { value: "fit", label: "Fit", settings: {} },
    { value: "fill", label: "Fill", settings: {} },
  ],
  resolution: [
    { value: "auto", label: "Automatic", settings: {} },
    {
      value: "native",
      label: "Native",
      settings: { maxWidth: 7680, maxHeight: 4320, keepSize: true },
    },
    size("4K", 3840, 2160),
    size("1440p", 2560, 1440),
    size("1080p", 1920, 1080),
    size("720p", 1280, 720),
  ],
  frameRate: [120, 60, 30].map(frameRate),
  bitrate: [50, 35, 20, 10, 5, 2].map(bitrate),
};

const DEFAULT_CHOICES: StreamChoices = {
  mode: "auto",
  scale: "fit",
  resolution: "auto",
  frameRate: "60",
  bitrate: "20",
};

function findOption(choice: StreamChoice, value: unknown): Option | undefined {
  return STREAM_OPTIONS[choice].find((option) => option.value === value);
}

export function toStreamSettings(choices: StreamChoices): StreamSettings {
  return {
    ...findOption("resolution", choices.resolution)?.settings,
    ...findOption("frameRate", choices.frameRate)?.settings,
    ...findOption("bitrate", choices.bitrate)?.settings,
  };
}

function readChoices(): StreamChoices {
  try {
    const stored = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? "{}") as Partial<StreamChoices>;
    const known = (choice: StreamChoice) =>
      findOption(choice, stored[choice])?.value ?? DEFAULT_CHOICES[choice];
    const legacy = ["resolution", "frameRate", "bitrate"].some((key) => Object.hasOwn(stored, key));
    return {
      mode: stored.mode === undefined && legacy ? "manual" : known("mode"),
      scale: known("scale"),
      resolution: known("resolution"),
      frameRate: known("frameRate"),
      bitrate: known("bitrate"),
    };
  } catch {
    return DEFAULT_CHOICES;
  }
}

function writeChoices(choices: StreamChoices): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(choices));
  } catch {
    return;
  }
}

function sizesItself({ mode, resolution }: StreamChoices): boolean {
  return mode === "auto" || resolution === "auto";
}

function initialAdaptation() {
  return { quality: initialQuality(), size: initialSize() };
}

export function useStreamChoices(connected: boolean) {
  const [saved, setSaved] = useState(readChoices);
  const [adaptation, setAdaptation] = useState(initialAdaptation);
  const auto = saved.mode === "auto";
  const fast = useHighRefresh(connected && auto);
  const automaticSize = sizesItself(saved);
  const base: StreamSettings = auto ? limits(adaptation.quality) : toStreamSettings(saved);
  const settings = automaticSize ? sizeLimits(adaptation.size, base) : base;
  const choices = auto
    ? {
        ...saved,
        resolution: "auto",
        frameRate: String(settings.maxFps),
        bitrate: String((settings.maxKbps ?? 20_000) / 1000),
      }
    : saved;

  function choose(choice: StreamChoice, value: string) {
    if (!findOption(choice, value)) return;
    const next =
      choice === "mode" || choice === "scale"
        ? { ...saved, [choice]: value }
        : { ...choices, mode: "manual", [choice]: value };
    if (next.mode !== saved.mode)
      setAdaptation((previous) => ({ ...previous, quality: initialQuality() }));
    if (sizesItself(next) !== automaticSize)
      setAdaptation((previous) => ({ ...previous, size: initialSize() }));
    setSaved(next);
    writeChoices(next);
  }

  function sample(stats: SessionStats) {
    if (!automaticSize || !connected || document.hidden) return;
    const highRefresh = fast.current;
    setAdaptation((previous) => {
      const maxFps = auto ? limits(previous.quality).maxFps : (base.maxFps ?? 60);
      const next = adaptSize(previous.size, stats, maxFps);
      if (!auto) return { ...previous, size: next };
      const mayRaise = highRefresh && (maxFps > 60 || !canGrow(next, stats, maxFps));
      return { quality: adaptQuality(previous.quality, stats, mayRaise), size: next };
    });
  }

  return { choices, settings, choose, sample, reset: () => setAdaptation(initialAdaptation()) };
}
