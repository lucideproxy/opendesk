import * as v from "valibot";
import { NoticeCode } from "./codes.ts";
import { GamepadMessage, GamepadStatusMessage } from "./gamepad.ts";
import { MaxHeight, MaxWidth } from "./picture-size.ts";

const Unit = v.pipe(v.number(), v.integer(), v.minValue(0), v.maxValue(65_535));
const Finite = v.pipe(v.number(), v.finite());

export const KeyMessage = v.object({
  type: v.literal("key"),
  code: v.pipe(v.string(), v.regex(/^[A-Za-z0-9]{1,32}$/)),
  down: v.boolean(),
});

export const MAX_TEXT_LENGTH = 256;
export const TextMessage = v.object({
  type: v.literal("text"),
  text: v.pipe(v.string(), v.maxLength(MAX_TEXT_LENGTH), v.regex(/^\P{Cc}+$/u)),
});

export const ButtonMessage = v.object({
  type: v.literal("button"),
  button: v.pipe(v.number(), v.integer(), v.minValue(0), v.maxValue(4)),
  down: v.boolean(),
  x: v.optional(Unit),
  y: v.optional(Unit),
});

export const WheelMessage = v.object({ type: v.literal("wheel"), dx: Finite, dy: Finite });
export const ReleaseMessage = v.object({ type: v.literal("release") });
export const SettingsMessage = v.object({
  type: v.literal("settings"),
  maxKbps: v.pipe(v.number(), v.integer(), v.minValue(250), v.maxValue(100_000)),
  maxFps: v.pipe(v.number(), v.integer(), v.minValue(1), v.maxValue(240)),
  size: v.optional(v.object({ maxWidth: MaxWidth, maxHeight: MaxHeight, keep: v.boolean() })),
});

export const MAX_VIEWPORT_SIDE = 16_384;
const ViewportSide = v.pipe(v.number(), v.integer(), v.minValue(1), v.maxValue(MAX_VIEWPORT_SIDE));
export const ViewportMessage = v.object({
  type: v.literal("viewport"),
  width: ViewportSide,
  height: ViewportSide,
});

export const SoundMessage = v.object({ type: v.literal("sound"), on: v.boolean() });

export const PingMessage = v.object({ type: v.literal("ping"), id: v.number(), time: Finite });

export const DisplayMessage = v.object({
  type: v.literal("display"),
  width: v.pipe(v.number(), v.integer(), v.minValue(1)),
  height: v.pipe(v.number(), v.integer(), v.minValue(1)),
});
export const PongMessage = v.object({ type: v.literal("pong"), id: v.number(), time: Finite });
export const StatsMessage = v.object({
  type: v.literal("stats"),
  fps: Finite,
  kbps: Finite,
  encodeMs: Finite,
});
export const NoticeMessage = v.object({ type: v.literal("notice"), code: NoticeCode });

export const MAX_CURSOR_SHAPES = 32;
export const MAX_CURSOR_PIXELS = 1024;
const CursorId = v.pipe(v.number(), v.integer(), v.minValue(0), v.maxValue(2_147_483_647));
const CursorLength = v.pipe(v.number(), v.gtValue(0), v.maxValue(512));
const DisplayPoints = v.pipe(v.number(), v.minValue(1), v.maxValue(65_535));
const CursorOffset = v.pipe(v.number(), v.minValue(0), v.maxValue(512));

function hasSafePngSize(image: string): boolean {
  const header = atob(image.slice(0, 32));
  if (header.slice(12, 16) !== "IHDR") return false;
  const view = new DataView(Uint8Array.from(header, (byte) => byte.charCodeAt(0)).buffer);
  return [view.getUint32(16), view.getUint32(20)].every(
    (side) => side >= 1 && side <= MAX_CURSOR_PIXELS,
  );
}

export const CursorShapeMessage = v.object({
  type: v.literal("cursor-shape"),
  id: CursorId,
  width: CursorLength,
  height: CursorLength,
  hotspotX: CursorOffset,
  hotspotY: CursorOffset,
  image: v.pipe(
    v.string(),
    v.minLength(64),
    v.maxLength(49_152),
    v.regex(/^iVBORw0KGgo[A-Za-z0-9+/]+={0,2}$/),
    v.check(hasSafePngSize),
  ),
});
export const CursorMessage = v.variant("mode", [
  v.object({
    type: v.literal("cursor"),
    mode: v.literal("shape"),
    id: CursorId,
    displayWidth: DisplayPoints,
  }),
  v.object({ type: v.literal("cursor"), mode: v.picklist(["hidden", "video"]) }),
]);

export const ControlFromViewer = v.variant("type", [
  KeyMessage,
  TextMessage,
  ButtonMessage,
  WheelMessage,
  ReleaseMessage,
  SettingsMessage,
  ViewportMessage,
  SoundMessage,
  PingMessage,
  GamepadMessage,
]);
export const ControlFromHost = v.variant("type", [
  DisplayMessage,
  PongMessage,
  StatsMessage,
  NoticeMessage,
  CursorShapeMessage,
  CursorMessage,
  GamepadStatusMessage,
]);

export type ControlFromViewer = v.InferOutput<typeof ControlFromViewer>;
export type ControlFromHost = v.InferOutput<typeof ControlFromHost>;
