import {
  type ControlFromHost,
  type ControlFromViewer,
  encodeGamepad,
  GAMEPAD_BUTTONS,
  type GamepadPacket,
} from "@opendesk/protocol";

const neutral: GamepadPacket = {
  sequence: 1,
  buttons: 0,
  leftTrigger: 0,
  rightTrigger: 0,
  leftX: 0,
  leftY: 0,
  rightX: 0,
  rightY: 0,
};

const malformed: GamepadPacket[] = [
  { ...neutral, buttons: 1 << 6 },
  { ...neutral, buttons: 1 << 7 },
  { ...neutral, buttons: 1 << 18 },
  { ...neutral, buttons: 0x8000_0000 },
  { ...neutral, leftX: -32_768 },
  { ...neutral, leftY: -32_768 },
  { ...neutral, rightX: -32_768 },
  { ...neutral, rightY: -32_768 },
];

export function buildGamepadFixtures() {
  const fromViewer: ControlFromViewer[] = [
    { type: "gamepad", layout: "xbox", sequence: 0 },
    { type: "gamepad", layout: "playstation", sequence: 4_294_967_295 },
    { type: "gamepad", layout: "off", sequence: 12 },
  ];
  const fromHost: ControlFromHost[] = [
    { type: "gamepad", layout: "xbox", status: "ready" },
    { type: "gamepad", layout: "playstation", status: "driver-missing" },
    { type: "gamepad", layout: "xbox", status: "unsupported" },
    { type: "gamepad", layout: "xbox", status: "failed" },
  ];
  const invalidFromViewer = [
    { type: "gamepad", layout: "switch", sequence: 0 },
    { type: "gamepad", layout: "xbox" },
    { type: "gamepad", sequence: 0 },
    { type: "gamepad", layout: "xbox", sequence: -1 },
    { type: "gamepad", layout: "xbox", sequence: 0.5 },
    { type: "gamepad", layout: "xbox", sequence: 4_294_967_296 },
    { type: "gamepad", layout: "xbox", status: "ready" },
  ];
  const invalidFromHost = [
    { type: "gamepad", layout: "off", status: "ready" },
    { type: "gamepad", layout: "xbox", status: "plugged" },
    { type: "gamepad", layout: "xbox" },
    { type: "gamepad", status: "ready" },
  ];
  const packets: GamepadPacket[] = [
    neutral,
    {
      sequence: 4_294_967_295,
      buttons: GAMEPAD_BUTTONS,
      leftTrigger: 255,
      rightTrigger: 1,
      leftX: 32_767,
      leftY: -32_767,
      rightX: -1,
      rightY: 1,
    },
  ];
  const hex = encodeGamepad(neutral).toHex();
  return {
    fromViewer,
    fromHost,
    invalidFromViewer,
    invalidFromHost,
    packets: packets.map((packet) => ({ packet, hex: encodeGamepad(packet).toHex() })),
    invalidPackets: [
      "",
      "03",
      hex.slice(2),
      `${hex}00`,
      `01${hex.slice(2)}`,
      ...malformed.map((packet) => encodeGamepad(packet).toHex()),
    ],
  };
}
