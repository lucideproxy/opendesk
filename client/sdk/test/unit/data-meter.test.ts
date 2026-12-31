import { expect, test } from "bun:test";
import { DataMeter } from "../../src/stats/data-meter.ts";

type Counters = { id?: string; at: number; received?: number; sent?: number };

function report(...transports: Counters[]): RTCStatsReport {
  const entries = transports.map(({ id = "T", at, received, sent }) => ({
    id,
    type: "transport",
    timestamp: at,
    bytesReceived: received,
    bytesSent: sent,
  }));
  return new Map(entries.map((entry) => [entry.id, entry]));
}

test("counts from the start of the connection and adds only what is new", () => {
  const meter = new DataMeter();
  meter.record(report({ at: 1, received: 1000, sent: 100 }));
  meter.record(report({ at: 2, received: 1500, sent: 120 }));
  expect(meter.usage).toEqual({ receivedBytes: 1500, sentBytes: 120 });
});

test("ignores repeated and late reports", () => {
  const meter = new DataMeter();
  meter.record(report({ at: 2, received: 1500, sent: 120 }));
  meter.record(report({ at: 2, received: 1500, sent: 120 }));
  meter.record(report({ at: 1, received: 1000, sent: 100 }));
  meter.record(report({ at: 3, received: 1600, sent: 130 }));
  expect(meter.usage).toEqual({ receivedBytes: 1600, sentBytes: 130 });
});

test("keeps the total when a counter starts over", () => {
  const meter = new DataMeter();
  meter.record(report({ at: 1, received: 1000, sent: 100 }));
  meter.record(report({ at: 2, received: 50, sent: 110 }));
  expect(meter.usage).toEqual({ receivedBytes: 1050, sentBytes: 110 });
});

test("counts a new connection in full even when it has moved more than the last one", () => {
  const meter = new DataMeter();
  meter.record(report({ at: 5, received: 1000, sent: 100 }));
  meter.startConnection();
  meter.record(report({ at: 1, received: 3000, sent: 300 }));
  expect(meter.usage).toEqual({ receivedBytes: 4000, sentBytes: 400 });
});

test("adds separate transports together", () => {
  const meter = new DataMeter();
  meter.record(
    report({ id: "A", at: 1, received: 10, sent: 1 }, { id: "B", at: 1, received: 20, sent: 2 }),
  );
  expect(meter.usage).toEqual({ receivedBytes: 30, sentBytes: 3 });
});

test("has no total until the browser counts both directions, then keeps the last one", () => {
  const meter = new DataMeter();
  meter.record(report());
  meter.record(report({ at: 1, received: 10 }));
  expect(meter.usage).toBeNull();
  meter.record(report({ at: 2, received: 10, sent: 0 }));
  meter.record(report());
  expect(meter.usage).toEqual({ receivedBytes: 10, sentBytes: 0 });
});
