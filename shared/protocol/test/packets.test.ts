import { expect, test } from "bun:test";
import pointer from "../../fixtures/pointer.json";
import timing from "../../fixtures/timing.json";
import {
  decodePointer,
  decodeTimingBits,
  encodePointer,
  encodeTimingBits,
  isNewer,
  type PointerPacket,
  parsePairingCode,
  randomPairingCode,
} from "../src/index.ts";

test("pointer packets match their bytes", () => {
  for (const item of pointer.packets) {
    const packet = item.packet as PointerPacket;
    expect(encodePointer(packet).toHex()).toBe(item.hex);
    expect(decodePointer(Uint8Array.fromHex(item.hex))).toEqual(packet);
  }
  for (const hex of pointer.invalid) expect(decodePointer(Uint8Array.fromHex(hex))).toBeNull();
});

test("sequence comparison wraps around", () => {
  for (const item of pointer.ordering) {
    expect(isNewer(item.sequence, item.last)).toBe(item.newer);
  }
});

test("timing codes detect a flipped bit", () => {
  for (const { bits, ...code } of timing) {
    const values = Array.from(bits, (bit) => bit === "1");
    expect(encodeTimingBits(code)).toEqual(values);
    expect(decodeTimingBits(values)).toEqual(code);
    expect(decodeTimingBits(values.with(5, !values[5]))).toBeNull();
  }
});

test("codes round trip", () => {
  const code = randomPairingCode();
  expect(parsePairingCode(`${code.lookup}${code.secret}`)).toEqual(code);
});
