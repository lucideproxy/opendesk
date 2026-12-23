import {
  encodePointer,
  encodeTimingBits,
  isNewer,
  type PointerPacket,
  type TimingCode,
} from "@dididesk/protocol";

export function buildPointerFixtures() {
  const packets: PointerPacket[] = [
    { kind: "absolute", sequence: 1, x: 0, y: 0 },
    { kind: "absolute", sequence: 4_294_967_295, x: 65_535, y: 32_768 },
    { kind: "relative", sequence: 2, totalX: -5, totalY: 12 },
    { kind: "relative", sequence: 3, totalX: 2_147_483_647, totalY: -2_147_483_648 },
  ];
  const ordering = [
    [2, 1],
    [1, 1],
    [1, 2],
    [0, 4_294_967_295],
    [4_294_967_295, 0],
    [2_147_483_648, 0],
  ] as const;
  return {
    packets: packets.map((packet) => ({ packet, hex: encodePointer(packet).toHex() })),
    invalid: ["", "01", "0301000000000000", "020100000000000000"],
    ordering: ordering.map(([sequence, last]) => ({
      sequence,
      last,
      newer: isNewer(sequence, last),
    })),
  };
}

export function buildTimingFixtures() {
  const codes: TimingCode[] = [
    { frame: 0, capturedAt: 0 },
    { frame: 1, capturedAt: 123_456_789 },
    { frame: 4_294_967_295, capturedAt: 2_863_311_530 },
  ];
  return codes.map((code) => ({
    ...code,
    bits: encodeTimingBits(code)
      .map((bit) => (bit ? "1" : "0"))
      .join(""),
  }));
}
