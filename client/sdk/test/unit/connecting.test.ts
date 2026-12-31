import { afterEach, beforeEach, expect, setSystemTime, test } from "bun:test";
import { verifyDescription } from "@opendesk/grants";
import { openDevice } from "../../src/device/index.ts";
import { connect } from "../../src/index.ts";
import { MACHINE_ID, OFFER_SDP } from "./support/fake-host.ts";
import { FakePeerConnection } from "./support/fake-peer.ts";
import { FakeSocket } from "./support/fake-socket.ts";
import { defineValue } from "./support/page.ts";
import { until } from "./support/until.ts";
import { setStage, useCodecs } from "./support/viewer.ts";

function blocked(): never {
  throw new Error("storage is blocked");
}

let stage: Awaited<ReturnType<typeof setStage>>;
beforeEach(async () => {
  stage = await setStage();
});
afterEach(() => {
  setSystemTime();
  stage.strike();
});

test("connects over the first route and reports each state", async () => {
  const { host, view } = stage;
  const viewer = view();
  expect(viewer.session.state).toEqual({ status: "connecting", route: null });
  await viewer.reaches("connected");
  expect(viewer.states).toEqual([
    { status: "connecting", route: "cloudflare" },
    { status: "connected", route: "cloudflare", relayed: false, canControl: true },
  ]);
  expect(viewer.errors).toEqual([]);
  expect(host.socket.url.href).toBe(`wss://desk.example.com/api/signal/${MACHINE_ID}?role=viewer`);
  expect(host.socket.protocols).toEqual(["opendesk.v1", `auth.${host.lastRequest.grant}`]);
});

test("asks for a grant with a new session key every time", async () => {
  const { host, view } = stage;
  await view().reaches("connected");
  await view().reaches("connected");
  expect(host.grantRequests).toHaveLength(2);
  expect(new Set(host.grantRequests).size).toBe(2);
});

test("signs the answer over the host's challenge with the session key", async () => {
  const { host, view } = stage;
  await view().reaches("connected");
  const [answer] = host.answers;
  const [viewerKey] = host.grantRequests;
  if (!answer || !viewerKey) throw new Error("the viewer sent no answer");
  const { sessionId, attempt, sdp, signature } = answer;
  const description = { kind: "answer" as const, machineId: MACHINE_ID, sessionId, attempt, sdp };
  expect(
    await verifyDescription(viewerKey, { ...description, challenge: host.challenge }, signature),
  ).toBe(true);
  expect(host.peer.remoteDescription).toEqual({ type: "offer", sdp: OFFER_SDP });
});

test("sends its candidates only after the answer", async () => {
  const { host, view } = stage;
  await view().reaches("connected");
  const types = host.socket.sent.map(({ type }) => type);
  expect(types).toEqual(["session.request", "session.answer", "session.candidate"]);
});

test("holds host candidates until the offer is applied", async () => {
  const { host, view } = stage;
  host.handle = async (request, socket) => {
    const { sessionId, attempt } = request;
    host.sendIce(request, socket);
    socket.deliver({
      type: "session.candidate",
      sessionId,
      attempt,
      candidate: { candidate: "candidate:1", sdpMid: "0" },
    });
    socket.deliver(await host.signedOffer(request));
  };
  await view().reaches("connected");
  expect(host.peer.candidates).toEqual([
    { candidate: "candidate:1", sdpMid: "0", sdpMLineIndex: null, usernameFragment: null },
  ]);
});

test("keeps trying direct candidates after the browser rejects one", async () => {
  const { host, view } = stage;
  host.routes = ["direct", "cloudflare"];
  host.handle = async (request, socket) => {
    if (request.route !== "direct") return host.offer(request, socket);
    const { sessionId, attempt } = request;
    host.sendIce(request, socket);
    const { peer } = host;
    const add = peer.addIceCandidate.bind(peer);
    peer.addIceCandidate = () => {
      peer.addIceCandidate = add;
      return Promise.reject(new DOMException("unsupported candidate", "OperationError"));
    };
    for (const candidate of ["unusable", "candidate:2 1 udp 1 192.0.2.2 9000 typ host"]) {
      socket.deliver({
        type: "session.candidate",
        sessionId,
        attempt,
        candidate: { candidate, sdpMid: "0" },
      });
    }
    socket.deliver(await host.signedOffer(request));
  };
  expect((await view().reaches("connected")).route).toBe("direct");
  expect(host.peer.candidates).toMatchObject([
    { candidate: "candidate:2 1 udp 1 192.0.2.2 9000 typ host" },
  ]);
  expect(host.requests).toHaveLength(1);
});

test("moves through the routes with a new attempt and peer connection each", async () => {
  const { host, view } = stage;
  host.workingRoutes = new Set(["direct"]);
  const viewer = view();
  await viewer.reaches("connected");
  expect(host.requests.map(({ route, attempt }) => [route, attempt])).toEqual([
    ["cloudflare", 1],
    ["coturn", 2],
    ["direct", 3],
  ]);
  expect(new Set(host.requests.map(({ sessionId }) => sessionId)).size).toBe(1);
  expect(new Set(host.requests.map(({ challenge }) => challenge)).size).toBe(3);
  const policies = FakePeerConnection.created.map((peer) => peer.configuration.iceTransportPolicy);
  expect(policies).toEqual(["relay", "relay", "all"]);
  const states = FakePeerConnection.created.map((peer) => peer.connectionState);
  expect(states).toEqual(["closed", "closed", "connected"]);
}, 5000);

test("tries the route that last worked first", async () => {
  const { host, view } = stage;
  host.workingRoutes = new Set(["coturn"]);
  host.routes = ["coturn", "cloudflare", "direct"];
  const first = view();
  await first.reaches("connected");
  first.session.close();
  host.requests.length = 0;
  host.routes = ["cloudflare", "coturn", "direct"];
  await view().reaches("connected");
  expect(host.requests.map(({ route }) => route)).toEqual(["coturn"]);
});

test("goes back to the first route ten minutes after settling for another", async () => {
  const { host, view } = stage;
  const minutes = (count: number) => new Date(start + count * 60_000);
  const start = Date.now();
  host.routes = ["direct", "cloudflare"];
  host.workingRoutes = new Set(["cloudflare"]);
  const routesTried = async (time: Date) => {
    setSystemTime(time);
    host.requests.length = 0;
    const viewer = view();
    await viewer.reaches("connected");
    viewer.session.close();
    return host.requests.map(({ route }) => route);
  };
  expect(await routesTried(minutes(0))).toEqual(["direct", "cloudflare"]);
  expect(await routesTried(minutes(9))).toEqual(["cloudflare"]);
  expect(await routesTried(minutes(11))).toEqual(["direct", "cloudflare"]);
  host.workingRoutes = new Set(["direct", "cloudflare"]);
  expect(await routesTried(minutes(22))).toEqual(["direct"]);
}, 5000);

test("forgets a route that an older version remembered for good", async () => {
  const { host, view } = stage;
  localStorage.setItem(`opendesk.route.${MACHINE_ID}`, "cloudflare");
  host.routes = ["direct", "cloudflare"];
  expect((await view().reaches("connected")).route).toBe("direct");
});

test("connects when localStorage is unavailable", async () => {
  defineValue(globalThis, "localStorage", { getItem: blocked, setItem: blocked });
  const state = await stage.view().reaches("connected");
  expect(state.route).toBe("cloudflare");
});

test("limits the routes to the ones the caller allows", async () => {
  const { host, view } = stage;
  host.workingRoutes = new Set();
  host.routes = ["cloudflare", "direct"];
  const state = await view({ routes: ["direct", "coturn"] }).reaches("closed");
  expect(state).toEqual({
    status: "closed",
    reason: "routes-failed",
    triedRoutes: [{ route: "direct", reason: "timeout" }],
  });
});

test("reports every route it tried and why each one failed", async () => {
  const { host, view } = stage;
  host.handle = async (request, socket) => {
    if (request.route === "cloudflare") {
      const { sessionId } = request;
      socket.deliver({ type: "server.error", code: "relay-limit", message: "limit", sessionId });
      return;
    }
    host.workingRoutes.clear();
    await host.offer(request, socket);
    if (request.route === "coturn") host.peer.become("failed");
  };
  const viewer = view();
  const triedRoutes = [
    { route: "cloudflare" as const, reason: "relay-limit" as const },
    { route: "coturn" as const, reason: "connection-failed" as const },
    { route: "direct" as const, reason: "timeout" as const },
  ];
  expect(await viewer.reaches("closed")).toEqual({
    status: "closed",
    reason: "routes-failed",
    triedRoutes,
  });
  expect(viewer.errors.map(({ code }) => code)).toEqual(["routes-failed"]);
  expect(viewer.errors[0]?.triedRoutes).toEqual(triedRoutes);
  expect(host.ends).toMatchObject([{ code: "route-failed" }]);
});

test("ignores offers for an old attempt or another session", async () => {
  const { host, view } = stage;
  host.handle = async (request, socket) => {
    if (request.attempt === 1) return;
    host.sendIce(request, socket);
    const forged = "A".repeat(86);
    const stale = await host.signedOffer({ ...request, attempt: 1 });
    socket.deliver({ ...stale, signature: forged });
    socket.deliver({ ...stale, attempt: 2, sessionId: "other_session_0123", signature: forged });
    await Bun.sleep(10);
    expect(host.answers).toEqual([]);
    socket.deliver(await host.signedOffer(request));
  };
  const viewer = view();
  await viewer.reaches("connected");
  expect(host.answers.map(({ attempt }) => attempt)).toEqual([2]);
});

test("closes when the host is offline", async () => {
  stage.host.isOnline = false;
  const viewer = stage.view();
  expect(await viewer.reaches("closed")).toEqual({ status: "closed", reason: "host-offline" });
  expect(stage.host.requests).toEqual([]);
});

test("closes when the server cannot be reached", async () => {
  stage.host.acceptsSockets = false;
  const viewer = stage.view();
  const { reason } = await viewer.reaches("closed");
  expect(reason).toBe("server-unreachable");
});

test("closes when the server never becomes ready", async () => {
  FakeSocket.onOpen = (socket) => socket.accept();
  const { reason } = await stage.view({ timing: { readyTimeoutMs: 20 } }).reaches("closed");
  expect(reason).toBe("server-unreachable");
});

test("passes on the reason when the host refuses", async () => {
  const { host, view } = stage;
  host.handle = ({ sessionId, attempt }, socket) =>
    socket.deliver({ type: "session.reject", sessionId, attempt, code: "busy" });
  const viewer = view();
  const { reason } = await viewer.reaches("closed");
  expect(reason).toBe("busy");
  expect(host.requests).toHaveLength(1);
});

test("tries the next route as soon as the host gives up on this one", async () => {
  const { host, view } = stage;
  host.routeTimeoutMs = 60_000;
  host.handle = async (request, socket) => {
    const { sessionId, attempt } = request;
    if (attempt === 1) {
      socket.deliver({ type: "session.end", sessionId, attempt, code: "route-failed" });
      return;
    }
    socket.deliver({ type: "session.end", sessionId, attempt: 1, code: "route-failed" });
    socket.deliver({ type: "session.reject", sessionId, attempt: 1, code: "busy" });
    await host.offer(request, socket);
  };
  expect((await view().reaches("connected")).route).toBe("coturn");
  expect(host.requests).toHaveLength(2);
});

for (const code of ["route-unavailable", "rate-limited"] as const) {
  test(`ignores a late ${code} error for an attempt it gave up on`, async () => {
    const { host, view } = stage;
    host.handle = async (request, socket) => {
      if (request.attempt === 1) return;
      const { sessionId } = request;
      socket.deliver({ type: "server.error", code, message: "late", sessionId, attempt: 1 });
      await host.offer(request, socket);
    };
    const viewer = view();
    expect((await viewer.reaches("connected")).route).toBe("coturn");
    expect(viewer.errors).toEqual([]);
  });
}

test("fails the attempt that a server error names", async () => {
  const { host, view } = stage;
  host.routeTimeoutMs = 60_000;
  host.handle = async (request, socket) => {
    const { sessionId, attempt } = request;
    if (attempt > 1) return host.offer(request, socket);
    const code = "route-unavailable";
    socket.deliver({ type: "server.error", code, message: "", sessionId, attempt });
  };
  expect((await view().reaches("connected")).route).toBe("coturn");
});

test("stays on a relay when the server allows a direct connection", async () => {
  const { host, view } = stage;
  host.handle = async (request, socket) => {
    const { sessionId, attempt, route } = request;
    const servers = { relayOnly: false, iceServers: [] };
    socket.deliver({ type: "session.ice", sessionId, attempt, route, ...servers });
    socket.deliver(await host.signedOffer(request));
  };
  await view({ routes: ["coturn"] }).reaches("connected");
  expect(host.peer.configuration.iceTransportPolicy).toBe("relay");
});

test("gives up on a getGrant that never answers", async () => {
  const viewer = stage.view({
    getGrant: () => new Promise(() => undefined),
    timing: { grantTimeoutMs: 20 },
  });
  expect((await viewer.reaches("closed")).reason).toBe("grant-failed");
  expect(viewer.errors[0]?.message).toContain("did not answer within");
});

function connectTo(serverUrl: string) {
  const { host, page } = stage;
  const { video, surface } = page;
  const hostKey = host.key.publicKey;
  return connect({
    serverUrl,
    machineId: MACHINE_ID,
    hostKey,
    video,
    input: surface,
    getGrant: host.getGrant,
  });
}

test("explains that a secure page needs a secure server", () => {
  defineValue(globalThis, "location", { protocol: "https:" });
  try {
    expect(() => connectTo("http://desk.example.com")).toThrow(/must start with https/);
    connectTo("http://localhost:3000").close();
    connectTo("https://desk.example.com").close();
  } finally {
    Reflect.deleteProperty(globalThis, "location");
  }
});

test("explains that the page itself must be secure", async () => {
  const { subtle } = crypto;
  defineValue(crypto, "subtle", undefined);
  try {
    expect(() => connectTo("https://desk.example.com")).toThrow(/over HTTPS or on localhost/);
    await expect(openDevice("ada")).rejects.toMatchObject({ code: "insecure-context" });
  } finally {
    defineValue(crypto, "subtle", subtle);
  }
});

test("keeps the cause when getGrant fails", async () => {
  const cause = new Error("not subscribed");
  const viewer = stage.view({ getGrant: () => Promise.reject(cause) });
  const { reason } = await viewer.reaches("closed");
  expect(reason).toBe("grant-failed");
  expect(viewer.errors[0]?.cause).toBe(cause);
});

test("reports only the real cause when getGrant throws at once", async () => {
  const cause = new Error("not signed in");
  const unhandled: unknown[] = [];
  const collect = (reason: unknown) => unhandled.push(reason);
  process.on("unhandledRejection", collect);
  try {
    const viewer = stage.view({
      getGrant: () => {
        throw cause;
      },
    });
    expect((await viewer.reaches("closed")).reason).toBe("grant-failed");
    expect(viewer.errors[0]?.cause).toBe(cause);
    await Bun.sleep(5);
  } finally {
    process.off("unhandledRejection", collect);
  }
  expect(unhandled).toEqual([]);
});

test("refuses a grant made for another viewer key", async () => {
  const { host, view } = stage;
  const viewer = view({ getGrant: () => host.getGrant({ viewerKey: "A".repeat(43) }) });
  const { reason } = await viewer.reaches("closed");
  expect(reason).toBe("grant-failed");
  expect(FakeSocket.opened).toEqual([]);
});

test("offers only the H.264 profiles the browser can decode", async () => {
  const { host, view } = stage;
  await view().reaches("connected");
  expect(host.lastRequest.video.codecs).toEqual(["h264-high", "h264-baseline"]);
  useCodecs([
    { mimeType: "video/H264", sdpFmtpLine: "packetization-mode=1;profile-level-id=42e01f" },
    { mimeType: "video/H264", sdpFmtpLine: "packetization-mode=0;profile-level-id=64001f" },
  ]);
  await view().reaches("connected");
  expect(host.lastRequest.video.codecs).toEqual(["h264-baseline"]);
  useCodecs([{ mimeType: "video/VP8" }]);
  const { reason } = await view().reaches("closed");
  expect(reason).toBe("unsupported-codec");
});

test("plays the track with the smallest delay the browser allows", async () => {
  const { host, page, view } = stage;
  await view().reaches("connected");
  expect(host.peer.receiver).toMatchObject({ jitterBufferTarget: 0, playoutDelayHint: 0 });
  expect(page.video.srcObject).toMatchObject({ tracks: [host.peer.receiver.track] });
  expect(page.video.muted).toBe(true);
  expect(page.video.playsInline).toBe(true);
});

test("retries blocked playback on the next gesture", async () => {
  const { page, view } = stage;
  let plays = 0;
  defineValue(page.video, "play", () => {
    plays += 1;
    return plays === 1 ? Promise.reject(new Error("not allowed")) : Promise.resolve();
  });
  const viewer = view();
  await until(() => viewer.errors.length > 0, "the blocked playback error");
  expect(viewer.errors.map(({ code }) => code)).toEqual(["playback-blocked"]);
  document.dispatchEvent(new PointerEvent("pointerdown"));
  document.dispatchEvent(new PointerEvent("pointerdown"));
  expect(plays).toBe(2);
  expect(viewer.session.state.status).toBe("connected");
});

test("sends the stream settings and later changes to the host", async () => {
  const { host, view } = stage;
  const hd = { maxWidth: 1280, maxHeight: 720, keep: false };
  const fullHd = { maxWidth: 1920, maxHeight: 1080, keep: true };
  const viewer = view({ settings: { maxKbps: 8000, maxFps: 30, maxWidth: 1280, maxHeight: 720 } });
  await viewer.reaches("connected");
  expect(host.lastRequest.video).toMatchObject({ maxWidth: 1280, maxHeight: 720, maxFps: 30 });
  viewer.session.updateSettings({ maxKbps: 4000 });
  viewer.session.updateSettings({ maxWidth: 1920, maxHeight: 1080, maxFps: 120, keepSize: true });
  expect(host.peer.control.control.filter(({ type }) => type === "settings")).toEqual([
    { type: "settings", maxKbps: 8000, maxFps: 30, size: hd },
    { type: "settings", maxKbps: 4000, maxFps: 30, size: hd },
    { type: "settings", maxKbps: 4000, maxFps: 120, size: fullHd },
  ]);
});

test("tells the host how much room the picture has, unless it only watches", async () => {
  const { host, view } = stage;
  const viewports = () => host.peer.control.control.filter(({ type }) => type === "viewport");
  await view().reaches("connected");
  expect(viewports()).toEqual([{ type: "viewport", width: 800, height: 600 }]);
  await view({ viewOnly: true }).reaches("connected");
  expect(viewports()).toEqual([]);
});

test("keeps the shape of the host's monitor while the input element is inert", async () => {
  const { host, page, view } = stage;
  const viewports = () => host.peer.control.control.filter(({ type }) => type === "viewport");
  page.surface.setAttribute("inert", "");
  await view().reaches("connected");
  expect(viewports()).toEqual([]);
  page.surface.removeAttribute("inert");
  await until(() => viewports().length > 0, "the size once control is back");
  expect(viewports()).toEqual([{ type: "viewport", width: 800, height: 600 }]);
});

test("passes on display sizes and notices", async () => {
  const { host, view } = stage;
  const viewer = view();
  const seen: unknown[] = [];
  viewer.session.on("display", (display) => seen.push(display));
  viewer.session.on("notice", (notice) => seen.push(notice));
  await viewer.reaches("connected");
  host.peer.control.deliver({ type: "display", width: 2560, height: 1440 });
  host.peer.control.deliver({ type: "notice", code: "input-permission-missing" });
  expect(seen).toEqual([{ width: 2560, height: 1440 }, { code: "input-permission-missing" }]);
});

test("throws a typed error for options that cannot work", () => {
  const { host, page } = stage;
  const options = {
    serverUrl: "https://desk.example.com",
    machineId: MACHINE_ID,
    hostKey: host.key.publicKey,
    getGrant: host.getGrant,
    video: page.video,
    input: null,
  };
  const broken = [
    { serverUrl: "desk.example.com" },
    { serverUrl: "ftp://desk.example.com" },
    { machineId: "short" },
    { hostKey: "short" },
    { settings: { maxFps: 0 } },
  ];
  for (const change of broken) {
    expect(() => connect({ ...options, ...change })).toThrow(
      expect.objectContaining({ code: "invalid-options" }),
    );
  }
});

test("a transport alone is not ready for input", async () => {
  const { host, view } = stage;
  host.delayControl.add("cloudflare");
  const viewer = view();
  await until(
    () => host.answers.length > 0 && host.peer.connectionState === "connected",
    "the transport",
  );
  expect(viewer.session.state.status).toBe("connecting");
  host.peer.control.readyState = "open";
  host.peer.control.dispatchEvent(new Event("open"));
  await viewer.reaches("connected");
  expect(host.requests).toHaveLength(1);
});

test("falls back when the transport connects but the control channel never opens", async () => {
  const { host, view } = stage;
  host.delayControl.add("cloudflare");
  const viewer = view();
  expect((await viewer.reaches("connected")).route).toBe("coturn");
  expect(host.requests.map(({ route }) => route)).toEqual(["cloudflare", "coturn"]);
});
