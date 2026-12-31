import * as v from "valibot";

export const GamepadLayout = v.picklist(["xbox", "playstation"]);
export type GamepadLayout = v.InferOutput<typeof GamepadLayout>;

export const GamepadStatus = v.picklist(["ready", "driver-missing", "unsupported", "failed"]);
export type GamepadStatus = v.InferOutput<typeof GamepadStatus>;

const Sequence = v.pipe(v.number(), v.integer(), v.minValue(0), v.maxValue(4_294_967_295));

export const GamepadMessage = v.object({
  type: v.literal("gamepad"),
  layout: v.picklist([...GamepadLayout.options, "off"]),
  sequence: Sequence,
});

export const GamepadStatusMessage = v.object({
  type: v.literal("gamepad"),
  layout: GamepadLayout,
  status: GamepadStatus,
});

export type GamepadState = {
  buttons: number;
  leftTrigger: number;
  rightTrigger: number;
  leftX: number;
  leftY: number;
  rightX: number;
  rightY: number;
};

export type GamepadPacket = GamepadState & { sequence: number };

export const GAMEPAD_BUTTONS = 0x3_ff3f;
export const GAMEPAD_STICK_RANGE = 32_767;

const KIND = 3;
const LENGTH = 19;

export function encodeGamepad(packet: GamepadPacket): Uint8Array<ArrayBuffer> {
  const bytes = new Uint8Array(LENGTH);
  const view = new DataView(bytes.buffer);
  view.setUint8(0, KIND);
  view.setUint32(1, packet.sequence, true);
  view.setUint32(5, packet.buttons, true);
  view.setUint8(9, packet.leftTrigger);
  view.setUint8(10, packet.rightTrigger);
  view.setInt16(11, packet.leftX, true);
  view.setInt16(13, packet.leftY, true);
  view.setInt16(15, packet.rightX, true);
  view.setInt16(17, packet.rightY, true);
  return bytes;
}

export function decodeGamepad(bytes: Uint8Array): GamepadPacket | null {
  if (bytes.length !== LENGTH || bytes[0] !== KIND) return null;
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const packet = {
    sequence: view.getUint32(1, true),
    buttons: view.getUint32(5, true),
    leftTrigger: view.getUint8(9),
    rightTrigger: view.getUint8(10),
    leftX: view.getInt16(11, true),
    leftY: view.getInt16(13, true),
    rightX: view.getInt16(15, true),
    rightY: view.getInt16(17, true),
  };
  const sticks = [packet.leftX, packet.leftY, packet.rightX, packet.rightY];
  if ((packet.buttons & ~GAMEPAD_BUTTONS) !== 0) return null;
  return sticks.every((axis) => axis >= -GAMEPAD_STICK_RANGE) ? packet : null;
}
