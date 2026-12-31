import { afterEach, beforeEach, expect, test } from "bun:test";
import { FakePeerConnection } from "./support/fake-peer.ts";
import { FakeSocket } from "./support/fake-socket.ts";
import { until } from "./support/until.ts";
import { setStage } from "./support/viewer.ts";

let stage: Awaited<ReturnType<typeof setStage>>;
beforeEach(async () => {
  stage = await setStage();
});
afterEach(() => stage.strike());

test("reconnects with a new session after a drop", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  const dropped = host.peer;
  dropped.become("failed");
  await until(() => FakePeerConnection.created.length === 2, "a second peer connection");
  await viewer.reaches("connected");
  expect(viewer.states.slice(2)).toEqual([
    { status: "reconnecting", route: null, retry: 1 },
    { status: "reconnecting", route: "cloudflare", retry: 1 },
    { status: "connected", route: "cloudflare", relayed: false, canControl: true },
  ]);
  expect(viewer.errors.map(({ code }) => code)).toEqual(["connection-lost"]);
  expect(host.requests.map(({ attempt }) => attempt)).toEqual([1, 1]);
  expect(new Set(host.requests.map(({ sessionId }) => sessionId)).size).toBe(2);
  expect(host.ends).toMatchObject([{ sessionId: host.requests[0]?.sessionId }]);
  expect(dropped.connectionState).toBe("closed");
  expect(FakeSocket.opened.map(({ readyState }) => readyState)).toEqual([
    FakeSocket.CLOSED,
    FakeSocket.OPEN,
  ]);
});

test("asks for a fresh grant for every new connection", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  host.peer.become("failed");
  await until(() => host.requests.length === 2, "the retry");
  expect(host.grantRequests).toHaveLength(2);
  expect(host.grantRequests[0]).toBe(host.grantRequests[1]);
  expect(host.requests[1]?.grant).not.toBe(host.requests[0]?.grant);
});

test("keeps one grant for every route, unless it is about to expire", async () => {
  const { host, view } = stage;
  host.handle = ({ sessionId }, socket) =>
    socket.deliver({ type: "server.error", code: "relay-limit", message: "limit", sessionId });
  await view().reaches("closed");
  expect(host.requests).toHaveLength(3);
  expect(host.grantRequests).toHaveLength(1);

  const now = Date.now;
  let elapsed = 0;
  Date.now = () => now() + elapsed;
  try {
    host.handle = ({ sessionId }, socket) => {
      elapsed += 100_000;
      socket.deliver({ type: "server.error", code: "relay-limit", message: "limit", sessionId });
    };
    await view().reaches("closed");
  } finally {
    Date.now = now;
  }
  expect(host.requests).toHaveLength(6);
  expect(host.grantRequests).toHaveLength(4);
});

test("rides out a short interruption", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  host.peer.become("disconnected");
  host.peer.become("connected");
  await Bun.sleep(50);
  expect(viewer.session.state.status).toBe("connected");
  expect(host.requests).toHaveLength(1);
  host.peer.become("disconnected");
  await until(() => host.requests.length === 2, "a retry after a long interruption");
});

test("starts over as soon as the server connection drops", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  const abandoned = host.peer;
  host.socket.drop(1012);
  await until(() => host.requests.length === 2, "a new session", 100);
  await viewer.reaches("connected");
  expect(abandoned.connectionState).toBe("closed");
  expect(host.grantRequests).toHaveLength(2);
  expect(viewer.errors.map(({ code }) => code)).toEqual(["connection-lost"]);
});

test("notices a server connection that went silent", async () => {
  const { host, view } = stage;
  const viewer = view({ timing: { pingIntervalMs: 15 } });
  await viewer.reaches("connected");
  const { socket } = host;
  await until(() => socket.pings >= 3, "several answered pings");
  expect(host.requests).toHaveLength(1);
  socket.answersPings = false;
  await until(() => host.requests.length === 2, "a new session");
  expect(socket.readyState).toBe(FakeSocket.CLOSED);
});

test("closes for good when access is removed", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  host.socket.drop(4001);
  expect(await viewer.reaches("closed")).toEqual({ status: "closed", reason: "access-removed" });
  await Bun.sleep(10);
  expect(FakeSocket.opened).toHaveLength(1);
});

test("closes for good when the host stops trusting the grant's issuer", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  const { sessionId } = host.lastRequest;
  host.tell({ type: "session.end", sessionId, attempt: 1, code: "access-removed" });
  expect(await viewer.reaches("closed")).toEqual({ status: "closed", reason: "access-removed" });
  expect(viewer.errors.map(({ code }) => code)).toEqual(["access-removed"]);
  await Bun.sleep(10);
  expect(host.requests).toHaveLength(1);
});

const removals = {
  "the host's message": () => {
    const { sessionId } = stage.host.lastRequest;
    stage.host.tell({ type: "session.end", sessionId, attempt: 1, code: "access-removed" });
  },
  "the server's close code": () => stage.host.socket.drop(4001),
};
const removalOrders = [Object.entries(removals), Object.entries(removals).toReversed()];
for (const order of removalOrders) {
  for (const phase of ["connecting", "connected"] as const) {
    const first = order.map(([name]) => name).join(", then ");
    test(`reports removed access once while ${phase} by ${first}`, async () => {
      const { host, view } = stage;
      if (phase === "connecting") host.handle = () => undefined;
      const viewer = view();
      await until(() => host.requests.length === 1, "the request");
      await viewer.reaches(phase);
      for (const [, remove] of order) remove();
      await viewer.reaches("closed");
      await Bun.sleep(10);
      expect(viewer.states.filter(({ status }) => status === "closed")).toEqual([
        { status: "closed", reason: "access-removed" },
      ]);
      expect(viewer.errors.map(({ code }) => code)).toEqual(["access-removed"]);
      expect(FakeSocket.opened).toHaveLength(1);
    });
  }
}

test("honours removed access from an earlier attempt", async () => {
  const { host, view } = stage;
  host.handle = ({ sessionId, attempt }, socket) => {
    if (attempt === 1) {
      socket.deliver({ type: "session.end", sessionId, attempt, code: "route-failed" });
    } else {
      socket.deliver({ type: "session.end", sessionId, attempt: 1, code: "access-removed" });
    }
  };
  expect((await view().reaches("closed")).reason).toBe("access-removed");
  expect(host.requests).toHaveLength(2);
});

test("honours removed access between two attempts", async () => {
  const { host, view } = stage;
  host.handle = ({ sessionId, attempt }, socket) => {
    socket.deliver({ type: "session.end", sessionId, attempt, code: "route-failed" });
    socket.deliver({ type: "session.end", sessionId, attempt, code: "access-removed" });
  };
  expect((await view().reaches("closed")).reason).toBe("access-removed");
  expect(host.requests).toHaveLength(1);
});

test("ignores the end of an earlier attempt", async () => {
  const { host, view } = stage;
  host.handle = async (request, socket) => {
    const { sessionId, attempt } = request;
    if (attempt === 2) await host.offer(request, socket);
    else socket.deliver({ type: "session.end", sessionId, attempt, code: "route-failed" });
  };
  const viewer = view();
  await viewer.reaches("connected");
  const { sessionId } = host.lastRequest;
  host.tell({ type: "session.end", sessionId, attempt: 1, code: "host-stopped" });
  await Bun.sleep(10);
  expect(viewer.session.state.status).toBe("connected");
});

test("stays connected while the host is away from the server", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  host.tell({ type: "server.presence", hostOnline: false });
  await Bun.sleep(10);
  expect(viewer.session.state.status).toBe("connected");
});

test("gives up after the last retry", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  host.isOnline = false;
  host.peer.become("failed");
  const { reason } = await viewer.reaches("closed");
  expect(reason).toBe("host-offline");
  const retries = viewer.states.flatMap((state) =>
    state.status === "reconnecting" ? [state.retry] : [],
  );
  expect(retries).toEqual([1, 2, 3]);
});

for (const code of ["replaced", "host-stopped"] as const) {
  test(`stays closed after the host ends the session as ${code}`, async () => {
    const { host, view } = stage;
    const viewer = view();
    await viewer.reaches("connected");
    host.tell({ type: "session.end", sessionId: host.lastRequest.sessionId, attempt: 1, code });
    expect(viewer.session.state.status).toBe("connected");
    const { reason } = await viewer.reaches("closed");
    expect(reason).toBe(code);
    expect(viewer.errors).toEqual([]);
    await Bun.sleep(10);
    expect(host.requests).toHaveLength(1);
  });
}

test("waits for the host's reason when the control channel closes first", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  host.peer.control.dispatchEvent(new Event("close"));
  host.tell({
    type: "session.end",
    sessionId: host.lastRequest.sessionId,
    attempt: 1,
    code: "host-stopped",
  });
  const { reason } = await viewer.reaches("closed");
  expect(reason).toBe("host-stopped");
});

test("transport recovery cannot conceal a closed control channel", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  const peer = host.peer;
  peer.become("disconnected");
  peer.control.dispatchEvent(new Event("close"));
  peer.become("connected");
  await until(() => host.requests.length === 2, "reconnect after control closed");
  await viewer.reaches("connected");
  expect(viewer.errors.map(({ code }) => code)).toEqual(["connection-lost"]);
});

test.each([true, false])(
  "demotes a route after two early drops only with an allowed alternative (%p)",
  async (onlyOne) => {
    const { host, view } = stage;
    const viewer = view({ routes: onlyOne ? ["direct"] : ["direct", "cloudflare"] });
    for (let i = 0; i < 2; i++) {
      expect((await viewer.reaches("connected")).route).toBe("direct");
      host.peer.become("failed");
      await until(() => host.requests.length === i + 2, "the next route attempt");
    }
    expect((await viewer.reaches("connected")).route).toBe(onlyOne ? "direct" : "cloudflare");
  },
);

test("disconnect grace does not make a broken route count as stable", async () => {
  const { host, view } = stage;
  const viewer = view({
    routes: ["direct", "cloudflare"],
    timing: { disconnectGraceMs: 160, stableAfterMs: 120 },
  });
  for (let i = 0; i < 2; i++) {
    expect((await viewer.reaches("connected")).route).toBe("direct");
    host.peer.become("disconnected");
    await until(() => host.requests.length === i + 2, "disconnect grace to expire");
  }
  expect((await viewer.reaches("connected")).route).toBe("cloudflare");
});

test("two socket closures never demote a working media route", async () => {
  const { host, view } = stage;
  const viewer = view();
  for (let i = 0; i < 2; i++) {
    await viewer.reaches("connected");
    host.socket.drop(1012);
    await until(() => host.requests.length === i + 2, "the next connection attempt");
  }
  expect((await viewer.reaches("connected")).route).toBe("cloudflare");
});

test("a stable interval clears early drops on a recovered route", async () => {
  const { host, view } = stage;
  const viewer = view({ timing: { stableAfterMs: 150 } });
  await viewer.reaches("connected");
  host.peer.become("failed");
  await until(() => host.requests.length === 2, "first retry");
  await viewer.reaches("connected");
  await Bun.sleep(180);
  host.peer.become("failed");
  await until(() => host.requests.length === 3, "retry after a stable connection");
  expect((await viewer.reaches("connected")).route).toBe("cloudflare");
});
