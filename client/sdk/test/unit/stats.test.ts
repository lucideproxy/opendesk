import { afterEach, beforeEach, expect, test } from "bun:test";
import { FakePeerConnection } from "./support/fake-peer.ts";
import { until } from "./support/until.ts";
import { setStage } from "./support/viewer.ts";

let stage: Awaited<ReturnType<typeof setStage>>;
beforeEach(async () => {
  stage = await setStage();
});
afterEach(() => stage.strike());

function report(peer: FakePeerConnection, totals: Record<string, number>): void {
  peer.stats.set("video", { id: "video", type: "inbound-rtp", kind: "video", ...totals });
}

function selectPath(peer: FakePeerConnection, remoteType: string): void {
  const entries = [
    { id: "T", type: "transport", selectedCandidatePairId: "P2" },
    { id: "P1", type: "candidate-pair", localCandidateId: "R", remoteCandidateId: "R" },
    { id: "P2", type: "candidate-pair", localCandidateId: "L", remoteCandidateId: "H" },
    { id: "R", type: "remote-candidate", candidateType: "relay" },
    { id: "L", type: "local-candidate", candidateType: "host" },
    { id: "H", type: "remote-candidate", candidateType: remoteType },
  ];
  for (const entry of entries) peer.stats.set(entry.id, entry);
}

test("measures the stream between two samples", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  const { peer } = host;
  selectPath(peer, "srflx");
  peer.control.deliver({ type: "stats", fps: 60, kbps: 9000, encodeMs: 4.5 });
  report(peer, {
    timestamp: 1000,
    bytesReceived: 1000,
    framesDecoded: 10,
    framesRendered: 9,
    packetsReceived: 100,
    framesDropped: 2,
    totalDecodeTime: 0.1,
    jitterBufferDelay: 1,
    jitterBufferEmittedCount: 10,
  });
  await Bun.sleep(30);
  expect(viewer.stats).toEqual([]);
  report(peer, {
    timestamp: 2000,
    bytesReceived: 126_000,
    framesDecoded: 60,
    framesRendered: 57,
    packetsReceived: 397,
    framesDropped: 4,
    totalDecodeTime: 0.2,
    jitterBufferDelay: 1.5,
    jitterBufferEmittedCount: 60,
    packetsLost: 3,
    framesPerSecond: 50,
    frameWidth: 1920,
    frameHeight: 1080,
  });
  const stats = await until(() => viewer.stats[0], "stats");
  expect(stats).toMatchObject({
    route: "cloudflare",
    relayed: false,
    kbps: 1000,
    fps: 50,
    packetsLost: 3,
    encodeMs: 4.5,
    packetLossRate: 0.01,
    sentFps: 60,
    renderedFps: 48,
    frameDropRate: 2 / 50,
    width: 1920,
    height: 1080,
  });
  expect(stats.decodeMs).toBeCloseTo(2);
  expect(stats.jitterBufferMs).toBeCloseTo(10);
});

test("measures the round trip with its own pings", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  const { peer } = host;
  const ping = await until(
    () => peer.control.control.find((message) => message.type === "ping"),
    "a ping",
  );
  await Bun.sleep(20);
  peer.control.deliver({ type: "pong", id: ping.id, time: 0 });
  peer.control.deliver({ type: "pong", id: 9999, time: 0 });
  report(peer, { timestamp: 1 });
  await Bun.sleep(20);
  report(peer, { timestamp: 2 });
  const { roundTripMs } = await until(() => viewer.stats[0], "stats");
  expect(roundTripMs).toBeGreaterThanOrEqual(15);
  expect(roundTripMs).toBeLessThan(200);
});

test("notices when the path moves to a relay on either side", async () => {
  const { host, view } = stage;
  host.workingRoutes = new Set(["direct"]);
  const viewer = view({ routes: ["direct"] });
  expect((await viewer.reaches("connected")).relayed).toBe(false);
  selectPath(host.peer, "relay");
  report(host.peer, { timestamp: 1 });
  await Bun.sleep(20);
  report(host.peer, { timestamp: 2 });
  await until(() => viewer.stats[0], "stats");
  expect(viewer.session.state).toMatchObject({ status: "connected", relayed: true });
});

test("derives fps over elapsed time and handles corrected loss counters", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  report(host.peer, { timestamp: 1000, framesDecoded: 20, packetsLost: 5, packetsReceived: 10 });
  await Bun.sleep(30);
  report(host.peer, { timestamp: 1500, framesDecoded: 40, packetsLost: 3, packetsReceived: 30 });
  expect(await until(() => viewer.stats[0], "first sample")).toMatchObject({
    fps: 40,
    packetLossRate: null,
    frameDropRate: null,
    renderedFps: null,
  });
});

function countData(peer: FakePeerConnection, at: number, received: number, sent: number): void {
  peer.stats.set("T", {
    id: "T",
    type: "transport",
    timestamp: at,
    bytesReceived: received,
    bytesSent: sent,
    selectedCandidatePairId: "P",
  });
  peer.stats.set("P", {
    id: "P",
    type: "candidate-pair",
    timestamp: at,
    bytesReceived: received,
    bytesSent: sent,
  });
  report(peer, { timestamp: at, bytesReceived: received });
}

test("adds up the session's data across a reconnect without counting it twice", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  const first = host.peer;
  countData(first, 1000, 4000, 400);
  await Bun.sleep(30);
  countData(first, 2000, 5000, 500);
  const before = await until(() => viewer.stats[0], "stats");
  expect(before.dataUsage).toEqual({ receivedBytes: 5000, sentBytes: 500 });

  first.become("failed");
  await until(() => host.peer !== first, "a second peer connection");
  await viewer.reaches("connected");
  countData(host.peer, 3000, 6000, 600);
  await Bun.sleep(30);
  countData(host.peer, 4000, 7000, 700);
  const after = await until(() => viewer.stats[1], "stats after the reconnect");
  expect(after.dataUsage).toEqual({ receivedBytes: 12_000, sentBytes: 1200 });
});

test("still reports the stream when the browser has no transport counters", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  report(host.peer, { timestamp: 1 });
  await Bun.sleep(30);
  report(host.peer, { timestamp: 2 });
  expect((await until(() => viewer.stats[0], "stats")).dataUsage).toBeNull();
});

test("counts what moved between the last sample and a drop", async () => {
  const { host, view } = stage;
  const viewer = view({ timing: { statsIntervalMs: 60_000 } });
  await viewer.reaches("connected");
  const first = host.peer;
  countData(first, 1000, 5000, 500);
  first.become("failed");
  await until(() => host.peer !== first, "a second peer connection");
  await viewer.reaches("connected");
  countData(host.peer, 2000, 300, 30);
  expect(await viewer.session.readDataUsage()).toEqual({ receivedBytes: 5300, sentBytes: 530 });
});

test("counts a route that failed before the one that worked", async () => {
  const { host, view } = stage;
  host.workingRoutes = new Set(["coturn"]);
  const viewer = view({ routes: ["cloudflare", "coturn"] });
  const failing = await until(() => FakePeerConnection.created[0], "the first route");
  countData(failing, 1000, 70, 60);
  await until(() => host.answers[0], "an answer");
  failing.become("failed");
  await viewer.reaches("connected");
  countData(host.peer, 2000, 300, 30);
  expect(await viewer.session.readDataUsage()).toEqual({ receivedBytes: 370, sentBytes: 90 });
});

test("has the final total after the session closed", async () => {
  const { host, view } = stage;
  const viewer = view({ timing: { statsIntervalMs: 60_000 } });
  await viewer.reaches("connected");
  countData(host.peer, 1000, 5000, 500);
  viewer.session.close();
  const total = { receivedBytes: 5000, sentBytes: 500 };
  expect(await viewer.session.readDataUsage()).toEqual(total);
  expect(await viewer.session.readDataUsage()).toEqual(total);
});

test("keeps the last total when the browser refuses a reading", async () => {
  const { host, view } = stage;
  const viewer = view({ timing: { statsIntervalMs: 60_000 } });
  await viewer.reaches("connected");
  countData(host.peer, 1000, 5000, 500);
  const total = await viewer.session.readDataUsage();
  host.peer.getStats = () => Promise.reject(new Error("no stats"));
  expect(await viewer.session.readDataUsage()).toEqual(total);
  viewer.session.close();
  expect(await viewer.session.readDataUsage()).toEqual(total);
  expect(viewer.errors).toEqual([]);
});
