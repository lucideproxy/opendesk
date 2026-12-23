import { type ControlFromViewer, SettingsMessage, VideoRequest } from "@opendesk/protocol";
import { safeParse } from "valibot";
import { OpenDeskError } from "../errors.ts";

export type StreamSettings = {
  maxWidth?: number | undefined;
  maxHeight?: number | undefined;
  maxFps?: number | undefined;
  maxKbps?: number | undefined;
  keepSize?: boolean | undefined;
};

export type ResolvedSettings = {
  [Name in keyof StreamSettings]-?: NonNullable<StreamSettings[Name]>;
};

export const DEFAULT_SETTINGS: ResolvedSettings = {
  maxWidth: 3840,
  maxHeight: 2160,
  maxFps: 60,
  maxKbps: 20_000,
  keepSize: false,
};

export function resolveSettings(
  settings: StreamSettings = {},
  base: ResolvedSettings = DEFAULT_SETTINGS,
): ResolvedSettings {
  const resolved = {
    maxWidth: settings.maxWidth ?? base.maxWidth,
    maxHeight: settings.maxHeight ?? base.maxHeight,
    maxFps: settings.maxFps ?? base.maxFps,
    maxKbps: settings.maxKbps ?? base.maxKbps,
    keepSize: settings.keepSize ?? base.keepSize,
  };
  const isValid =
    safeParse(VideoRequest, toVideoRequest(resolved, ["h264-baseline"])).success &&
    safeParse(SettingsMessage, toSettingsMessage(resolved)).success;
  if (!isValid) throw new OpenDeskError("invalid-options", "The stream settings are out of range");
  return resolved;
}

export function toVideoRequest(
  { maxWidth, maxHeight, maxFps }: ResolvedSettings,
  codecs: VideoRequest["codecs"],
): VideoRequest {
  return { codecs, maxWidth, maxHeight, maxFps, cursor: "local" };
}

export function toSettingsMessage(settings: ResolvedSettings): ControlFromViewer {
  const { maxWidth, maxHeight, maxFps, maxKbps, keepSize } = settings;
  const size = { maxWidth, maxHeight, keep: keepSize };
  return { type: "settings", maxKbps, maxFps, size };
}
