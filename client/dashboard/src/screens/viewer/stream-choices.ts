import type { StreamSettings } from "@opendesk/react";
import { useState } from "react";

type Option = { value: string; label: string; settings: StreamSettings };

export type StreamChoice = "resolution" | "frameRate" | "bitrate";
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
  resolution: [
    { value: "auto", label: "Automatic", settings: {} },
    size("4K", 3840, 2160),
    size("1440p", 2560, 1440),
    size("1080p", 1920, 1080),
    size("720p", 1280, 720),
  ],
  frameRate: [120, 60, 30].map(frameRate),
  bitrate: [50, 20, 10, 5, 2].map(bitrate),
};

const DEFAULT_CHOICES: StreamChoices = { resolution: "auto", frameRate: "60", bitrate: "20" };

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
    return {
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

export function useStreamChoices(): [StreamChoices, (choice: StreamChoice, value: string) => void] {
  const [choices, setChoices] = useState(readChoices);
  const choose = (choice: StreamChoice, value: string) => {
    const next = { ...choices, [choice]: value };
    setChoices(next);
    writeChoices(next);
  };
  return [choices, choose];
}
