import { describe, expect, test } from "bun:test";
import gamepad from "../../fixtures/gamepad.json";
import {
  ControlFromHost,
  ControlFromViewer,
  decodeGamepad,
  decodePointer,
  encodeGamepad,
  parseMessage,
} from "../src/index.ts";

describe("gamepad fixtures", () => {
  test("accepts every valid message unchanged", () => {
    for (const message of gamepad.fromViewer) {
      const parsed: unknown = parseMessage(ControlFromViewer, JSON.stringify(message));
      expect(parsed).toEqual(message);
    }
    for (const message of gamepad.fromHost) {
      const parsed: unknown = parseMessage(ControlFromHost, JSON.stringify(message));
      expect(parsed).toEqual(message);
    }
  });

  test("refuses every invalid message", () => {
    for (const message of gamepad.invalidFromViewer) {
      expect(parseMessage(ControlFromViewer, JSON.stringify(message))).toBeNull();
    }
    for (const message of gamepad.invalidFromHost) {
      expect(parseMessage(ControlFromHost, JSON.stringify(message))).toBeNull();
    }
  });

  test("packets round trip and are never read as pointer packets", () => {
    for (const { packet, hex } of gamepad.packets) {
      expect(encodeGamepad(packet).toHex()).toBe(hex);
      expect(decodeGamepad(Uint8Array.fromHex(hex))).toEqual(packet);
      expect(decodePointer(Uint8Array.fromHex(hex))).toBeNull();
    }
  });

  test("refuses malformed packets", () => {
    for (const hex of gamepad.invalidPackets) {
      expect(decodeGamepad(Uint8Array.fromHex(hex)), hex).toBeNull();
    }
  });
});
