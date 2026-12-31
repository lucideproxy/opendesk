import { expect, test } from "bun:test";
import { DataMeter } from "../../src/stats/data-meter.ts";

type Counters = { id?: string; type?: string; at: number; received?: number; sent?: number };

function report(...transports: Counters[]): RTCStatsReport {
  const entries = transports.map(({ id = "T", type = "transport", at, received, sent }) => ({
    id,
    type,
    timestamp: at,
    bytesReceived: received,
    bytesSent: sent,
  }));
  return new Map(entries.map((entry) => [entry.id, entry]));
}

function start() {
  const meter = new DataMeter();
  return { meter, connection: meter.startConnection() };
}

test("counts from the start of the connection and adds only what is new", () => {
  const { meter, connection } = start();
  connection.record(report({ at: 1, received: 1000, sent: 100 }));
  connection.record(report({ at: 2, received: 1500, sent: 120 }));
  expect(meter.usage).toEqual({ receivedBytes: 1500, sentBytes: 120 });
});

test("ignores repeated and late reports", () => {
  const { meter, connection } = start();
  connection.record(report({ at: 2, received: 1500, sent: 120 }));
  connection.record(report({ at: 2, received: 1500, sent: 120 }));
  connection.record(report({ at: 1, received: 1000, sent: 100 }));
  connection.record(report({ at: 3, received: 1600, sent: 130 }));
  expect(meter.usage).toEqual({ receivedBytes: 1600, sentBytes: 130 });
});

test("does not count bytes again when a counter moves backwards", () => {
  const { meter, connection } = start();
  connection.record(report({ at: 1, received: 51_000, sent: 100 }));
  connection.record(report({ at: 2, received: 50_000, sent: 110 }));
  expect(meter.usage).toEqual({ receivedBytes: 51_000, sentBytes: 110 });
  connection.record(report({ at: 3, received: 50_400, sent: 120 }));
  expect(meter.usage).toEqual({ receivedBytes: 51_400, sentBytes: 120 });
});

test("keeps connections apart when the last report of an old one arrives late", () => {
  const { meter, connection } = start();
  connection.record(report({ at: 5, received: 1000, sent: 100 }));
  const next = meter.startConnection();
  next.record(report({ at: 7, received: 3000, sent: 300 }));
  connection.record(report({ at: 6, received: 1200, sent: 110 }));
  next.record(report({ at: 8, received: 3500, sent: 310 }));
  expect(meter.usage).toEqual({ receivedBytes: 4700, sentBytes: 420 });
});

test("adds separate transports together", () => {
  const { meter, connection } = start();
  connection.record(
    report({ id: "A", at: 1, received: 10, sent: 1 }, { id: "B", at: 1, received: 20, sent: 2 }),
  );
  expect(meter.usage).toEqual({ receivedBytes: 30, sentBytes: 3 });
});

test("has no total until the browser counts both directions, then keeps the last one", () => {
  const { meter, connection } = start();
  connection.record(report());
  connection.record(report({ at: 1, received: 10 }));
  expect(meter.usage).toBeNull();
  connection.record(report({ at: 2, received: 10, sent: 0 }));
  connection.record(report());
  expect(meter.usage).toEqual({ receivedBytes: 10, sentBytes: 0 });
});

test("adds up candidate pairs in a browser without transport counters", () => {
  const { meter, connection } = start();
  const type = "candidate-pair";
  connection.record(
    report(
      { id: "T", at: 1 },
      { id: "A", type, at: 1, received: 100, sent: 10 },
      { id: "B", type, at: 1, received: 5, sent: 1 },
    ),
  );
  connection.record(report({ id: "B", type, at: 2, received: 50, sent: 4 }));
  expect(meter.usage).toEqual({ receivedBytes: 150, sentBytes: 14 });
});

test("never mixes transport and candidate pair counters in one connection", () => {
  const { meter, connection } = start();
  const pair = { id: "P", type: "candidate-pair", received: 100, sent: 10 };
  connection.record(report({ at: 1, received: 100, sent: 10 }, { ...pair, at: 1 }));
  connection.record(report({ ...pair, at: 2 }));
  expect(meter.usage).toEqual({ receivedBytes: 100, sentBytes: 10 });
});

test("waits for final readings and survives one that fails", async () => {
  const { meter, connection } = start();
  const reading = Promise.withResolvers<undefined>();
  meter.finishWith(Promise.reject(new Error("closed")));
  meter.finishWith(
    reading.promise.then(() => connection.record(report({ at: 1, received: 10, sent: 1 }))),
  );
  const settled = meter.settled();
  reading.resolve(undefined);
  await settled;
  expect(meter.usage).toEqual({ receivedBytes: 10, sentBytes: 1 });
});
