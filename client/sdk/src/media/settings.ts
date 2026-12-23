import { type ControlFromViewer, SettingsMessage, VideoRequest } from "@dididesk/protocol";
import { safeParse } from "valibot";
import { DidideskError } from "../errors.ts";

export type StreamSettings = {
  maxWidth?: number | undefined;
  maxHeight?: number | undefined;
  maxFps?: number | undefined;
  maxKbps?: number | undefined;
};

export type ResolvedSettings = Required<{ [Name in keyof StreamSettings]: number }>;

const DEFAULTS: ResolvedSettings = {
  maxWidth: 3840,
  maxHeight: 2160,
  maxFps: 60,
  maxKbps: 20_000,
};

export function resolveSettings(
  settings: StreamSettings = {},
  base: ResolvedSettings = DEFAULTS,
): ResolvedSettings {
  const resolved = {
    maxWidth: settings.maxWidth ?? base.maxWidth,
    maxHeight: settings.maxHeight ?? base.maxHeight,
    maxFps: settings.maxFps ?? base.maxFps,
    maxKbps: settings.maxKbps ?? base.maxKbps,
  };
  const isValid =
    safeParse(VideoRequest, toVideoRequest(resolved, ["h264-baseline"])).success &&
    safeParse(SettingsMessage, toSettingsMessage(resolved)).success;
  if (!isValid) throw new DidideskError("invalid-options", "The stream settings are out of range");
  return resolved;
}

export function toVideoRequest(
  { maxWidth, maxHeight, maxFps }: ResolvedSettings,
  codecs: VideoRequest["codecs"],
): VideoRequest {
  return { codecs, maxWidth, maxHeight, maxFps, cursor: "local" };
}

export function toSettingsMessage({ maxKbps, maxFps }: ResolvedSettings): ControlFromViewer {
  return { type: "settings", maxKbps, maxFps };
}
