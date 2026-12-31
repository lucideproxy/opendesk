import { describe, expect, test } from "bun:test";
import { randomId } from "@opendesk/grants";
import type { Route } from "@opendesk/protocol";
import type { IceProvider } from "../src/ice/provider.ts";
import { sessionAnswer, sessionOffer, sessionRequest } from "./contract/support/messages.ts";
import {
  createFakeRoom,
  createRelayProvider,
  type FakeSocket,
  ISSUER,
  MACHINE_ID,
  OTHER_ISSUER,
} from "./support/fake-room.ts";

const GRANT = "header.payload.signature";
const failing: IceProvider = {
  lifetimeSeconds: 600,
  issue: () => Promise.reject(new Error("provider is down")),
};

function types(socket: FakeSocket): string[] {
  return socket.take().map((message) => message.type);
}

async function startSession(changes: Parameters<typeof createFakeRoom>[0], route: Route) {
  const room = createFakeRoom(changes);
  const host = await room.connectHost();
  const viewer = await room.connectViewer();
  host.take();
  viewer.take();
  const request = sessionRequest(GRANT, route);
  await room.deliver(viewer, request);
  return { ...room, host, viewer, request, sessionId: request.sessionId };
}

describe("sessions", () => {
  test("survive when the room object is rebuilt for every message", async () => {
    const { provider } = createRelayProvider();
    const started = await startSession({ iceProviders: { cloudflare: provider } }, "cloudflare");
    const { host, viewer, sessionId, deliver } = started;
    expect(types(viewer)).toEqual(["session.ice"]);
    expect(types(host)).toEqual(["session.request"]);
    const offer = sessionOffer(sessionId);
    await deliver(host, offer);
    expect(viewer.take()).toEqual([offer]);
    const answer = sessionAnswer(sessionId);
    await deliver(viewer, answer);
    expect(host.take()).toEqual([answer]);
  });

  test("report a failing provider so the viewer can try the next route", async () => {
    const { provider } = createRelayProvider();
    const iceProviders = { cloudflare: failing, coturn: provider };
    const started = await startSession({ iceProviders }, "cloudflare");
    const { host, viewer, sessionId, deliver, logs } = started;
    expect(viewer.take()[0]).toMatchObject({
      type: "server.error",
      code: "route-unavailable",
      sessionId,
      attempt: 1,
    });
    expect(logs).toEqual([
      {
        level: "error",
        message: "ice route failed",
        route: "cloudflare",
        error: "Error: provider is down",
      },
    ]);
    await deliver(viewer, sessionRequest(GRANT, "coturn", { sessionId, attempt: 2 }));
    expect(types(viewer)).toEqual(["session.ice"]);
    expect(types(host)).toEqual(["session.request"]);
  });

  test("are answered with an error when checking the grant fails", async () => {
    const { provider } = createRelayProvider();
    let broken = true;
    const started = await startSession(
      {
        iceProviders: { direct: provider },
        confirmGrant: () =>
          broken ? Promise.reject(new Error("no database")) : Promise.resolve({ browser: null }),
      },
      "direct",
    );
    const { host, viewer, sessionId, request, deliver, logs } = started;
    expect(viewer.take()).toMatchObject([{ type: "server.error", code: "internal", sessionId }]);
    expect(host.take()).toEqual([]);
    expect(logs).toEqual([
      {
        level: "error",
        message: "answering a session request failed",
        machineId: MACHINE_ID,
        error: "Error: no database",
      },
    ]);
    broken = false;
    await deliver(viewer, request);
    expect(types(viewer)).toEqual(["session.ice"]);
  });

  test("are refused when the viewer asks too often", async () => {
    const consumed: string[] = [];
    const limiter = {
      consume: (rule: string, key: string) => {
        consumed.push(`${rule}:${key}`);
        return Promise.resolve(false);
      },
    };
    const { viewer, host } = await startSession({ limiter }, "direct");
    expect(viewer.take()[0]?.["code"]).toBe("rate-limited");
    expect(host.take()).toEqual([]);
    expect(consumed).toEqual([
      "session-request:user:user-hash",
      `session-request:machine:${MACHINE_ID}`,
    ]);
  });

  test("fit in a small attachment however many a viewer opens", async () => {
    const { provider, revoked } = createRelayProvider();
    const started = await startSession({ iceProviders: { cloudflare: provider } }, "cloudflare");
    const { viewer, deliver } = started;
    for (let count = 0; count < 9; count += 1) {
      await deliver(viewer, sessionRequest(GRANT, "cloudflare"));
    }
    const { peer } = viewer;
    expect(peer.role === "viewer" && peer.sessions.length).toBe(2);
    expect(revoked).toHaveLength(8);
  });
});

describe("relay credentials", () => {
  const code = "viewer-left";

  test("are revoked when either side ends or rejects the session", async () => {
    for (const [sender, message] of [
      ["viewer", { type: "session.end", attempt: 1, code }],
      ["host", { type: "session.end", attempt: 1, code: "host-stopped" }],
      ["host", { type: "session.reject", attempt: 1, code: "busy" }],
    ] as const) {
      const { provider, revoked } = createRelayProvider();
      const started = await startSession({ iceProviders: { cloudflare: provider } }, "cloudflare");
      await started.deliver(started[sender], { ...message, sessionId: started.sessionId });
      expect(revoked).toEqual(["user-1"]);
      await started.leave(started.viewer);
      expect(revoked).toEqual(["user-1"]);
    }
  });

  test("are revoked when the viewer disconnects or loses access", async () => {
    const { provider, revoked } = createRelayProvider();
    const iceProviders = { cloudflare: provider };
    const first = await startSession({ iceProviders }, "cloudflare");
    await first.leave(first.viewer);
    expect(revoked).toEqual(["user-1"]);
    const second = await startSession({ iceProviders }, "cloudflare");
    await second.freshRoom().disconnectIssuer("someone else");
    expect(second.viewer.closeCode).toBeNull();
    await second.freshRoom().disconnectIssuer("issuer");
    expect(second.viewer.closeCode).toBe(4001);
    await second.leave(second.viewer);
    expect(revoked).toEqual(["user-1", "user-2"]);
  });

  test("are revoked when a new attempt replaces them", async () => {
    const { provider, revoked } = createRelayProvider();
    const started = await startSession({ iceProviders: { cloudflare: provider } }, "cloudflare");
    const { sessionId, viewer } = started;
    await started.deliver(viewer, sessionRequest(GRANT, "cloudflare", { sessionId, attempt: 2 }));
    expect(revoked).toEqual(["user-1"]);
  });

  test("are revoked when the viewer leaves before they arrive", async () => {
    const gate = Promise.withResolvers<null>();
    const { provider, revoked } = createRelayProvider();
    const slow: IceProvider = {
      ...provider,
      issue: async () => {
        await gate.promise;
        return provider.issue();
      },
    };
    const room = createFakeRoom({ iceProviders: { cloudflare: slow } });
    const host = await room.connectHost();
    const viewer = await room.connectViewer();
    host.take();
    const delivery = room.deliver(viewer, sessionRequest(GRANT, "cloudflare"));
    await room.leave(viewer);
    gate.resolve(null);
    await delivery;
    expect(revoked).toEqual(["user-1"]);
    expect(host.take()).toEqual([]);
  });

  test("do not break the session when revoking fails", async () => {
    const { provider } = createRelayProvider();
    const stubborn = { ...provider, revoke: () => Promise.reject(new Error("gone")) };
    const started = await startSession({ iceProviders: { cloudflare: stubborn } }, "cloudflare");
    const { sessionId, host, logs } = started;
    host.take();
    await started.deliver(started.viewer, { type: "session.end", sessionId, attempt: 1, code });
    expect(types(host)).toEqual(["session.end"]);
    expect(logs[0]?.message).toBe("revoking relay credentials failed");
  });
});

describe("late endings", () => {
  test("keep the credentials of the newer attempt", async () => {
    const { provider, revoked } = createRelayProvider();
    const started = await startSession({ iceProviders: { cloudflare: provider } }, "cloudflare");
    const { host, viewer, sessionId, deliver } = started;
    await deliver(viewer, sessionRequest(GRANT, "cloudflare", { sessionId, attempt: 2 }));
    expect(revoked).toEqual(["user-1"]);
    const late = { type: "session.end", sessionId, attempt: 1 };
    await deliver(host, { ...late, code: "route-failed" });
    await deliver(host, { ...late, type: "session.reject", code: "busy" });
    await deliver(viewer, { ...late, code: "route-failed" });
    expect(revoked).toEqual(["user-1"]);
    await deliver(host, { ...late, code: "access-removed" });
    expect(revoked).toEqual(["user-1", "user-2"]);
  });
});

function gatedIssuers() {
  const gate = Promise.withResolvers<string[] | null>();
  return { gate, machineIssuers: () => gate.promise };
}

describe("joining", () => {
  test("drops a key that is revoked after the list was read", async () => {
    const { gate, machineIssuers } = gatedIssuers();
    const room = createFakeRoom({ machineIssuers });
    const { socket: host, joined } = room.joinHost();
    await room.freshRoom().disconnectIssuer(ISSUER);
    expect(host.received).toEqual([]);
    gate.resolve([ISSUER, OTHER_ISSUER]);
    await joined;
    expect(host.take()).toEqual([
      expect.objectContaining({ type: "server.ready", issuers: [OTHER_ISSUER] }) as never,
    ]);
    await room.freshRoom().disconnectIssuer(OTHER_ISSUER);
    expect(host.take()).toEqual([{ type: "server.revoked", issuer: OTHER_ISSUER }]);
  });

  test("passes on a disconnect that arrives while the host joins", async () => {
    const { gate, machineIssuers } = gatedIssuers();
    const room = createFakeRoom({ machineIssuers });
    const { socket: host, joined } = room.joinHost();
    await room.freshRoom().endSessions();
    expect(host.received).toEqual([]);
    gate.resolve([ISSUER]);
    await joined;
    expect(types(host)).toEqual(["server.ready", "server.disconnect"]);
  });

  test("keeps a host out of use until its list was sent", async () => {
    const { gate, machineIssuers } = gatedIssuers();
    const room = createFakeRoom({ machineIssuers });
    const { socket: host, joined } = room.joinHost();
    expect(room.freshRoom().hostOnline()).toBe(false);
    await room.deliver(host, "{}");
    expect(host.received).toEqual([]);
    gate.resolve([]);
    await joined;
    expect(room.freshRoom().hostOnline()).toBe(true);
  });

  test("turns away a viewer whose key is missing and a host whose machine is gone", async () => {
    const unknown = createFakeRoom({ machineIssuers: () => Promise.resolve([OTHER_ISSUER]) });
    const viewer = await unknown.connectViewer();
    const gone = createFakeRoom({ machineIssuers: () => Promise.resolve(null) });
    const host = await gone.connectHost();
    for (const socket of [viewer, host]) {
      expect(socket.closeCode).toBe(4001);
      expect(socket.received).toEqual([]);
    }
  });

  test("never reports a removal when the database fails", async () => {
    const room = createFakeRoom({
      machineIssuers: () => Promise.reject(new Error("no database")),
    });
    const host = await room.connectHost();
    expect(host.closeCode).toBe(1011);
    expect(host.received).toEqual([]);
    expect(room.logs).toHaveLength(1);
  });
});

test("a host hears about a removed key before the viewer is closed", async () => {
  const room = createFakeRoom();
  await room.connectHost();
  await room.connectViewer();
  room.journal.length = 0;
  await room.freshRoom().disconnectIssuer(ISSUER);
  expect(room.journal).toEqual(["host server.revoked", "viewer 4001"]);
});

describe("removed connections", () => {
  test("cannot act while their socket is still closing", async () => {
    const { provider, revoked } = createRelayProvider();
    const started = await startSession({ iceProviders: { cloudflare: provider } }, "cloudflare");
    const { host, viewer, sessionId, deliver, freshRoom } = started;
    await freshRoom().disconnectIssuer("issuer");
    host.take();
    viewer.take();
    const attempt = 2;
    await deliver(viewer, sessionRequest(GRANT, "cloudflare", { sessionId, attempt }));
    await deliver(viewer, { type: "session.candidate", sessionId, attempt, candidate: null });
    expect(host.take()).toEqual([]);
    expect(revoked).toEqual(["user-1"]);
  });

  test("cannot speak for the host after a newer host took over", async () => {
    const { provider } = createRelayProvider();
    const started = await startSession({ iceProviders: { cloudflare: provider } }, "cloudflare");
    const { host, viewer, sessionId, deliver, connectHost } = started;
    await connectHost();
    viewer.take();
    await deliver(host, sessionOffer(sessionId));
    expect(viewer.take()).toEqual([]);
  });
});

describe("connection limits", () => {
  test("refuse more viewers than an issuer or a machine may have", async () => {
    const room = createFakeRoom({ machineIssuers: () => Promise.resolve(["a", "b", "c"]) });
    const codes = async (issuer: string, count: number) => {
      const viewers = await Promise.all(
        Array.from({ length: count }, () => room.connectViewer(issuer)),
      );
      return viewers.filter(({ closeCode }) => closeCode === 4003).length;
    };
    expect(await codes("a", 20)).toBe(4);
    expect(await codes("b", 16)).toBe(0);
    expect(await codes("c", 1)).toBe(1);
    expect((await room.connectHost()).closeCode).toBeNull();
  });

  test("close a socket that floods the room but not one that trickles candidates", async () => {
    const { viewer, host, sessionId, clock, freshRoom } = await startSession(
      { iceProviders: { direct: createRelayProvider().provider } },
      "direct",
    );
    const room = freshRoom();
    const candidate = { type: "session.candidate", sessionId, attempt: 1, candidate: null };
    const flood = async (count: number, text: string) => {
      for (let sent = 0; sent < count; sent += 1) await room.receive(viewer.connection(), text);
    };
    for (let window = 0; window < 3; window += 1) {
      await flood(150, JSON.stringify(candidate));
      clock.advance(10_000);
    }
    expect(viewer.closeCode).toBeNull();
    await flood(201, JSON.stringify(candidate));
    expect(viewer.closeCode).toBe(4004);
    await flood(1, "x".repeat(100_000));
    const large = async () => {
      for (let sent = 0; sent < 11; sent += 1) {
        await room.receive(host.connection(), "x".repeat(100_000));
      }
    };
    await large();
    expect(host.closeCode).toBe(4004);
  });
});

describe("presence", () => {
  test("treats a host that stopped pinging as offline", async () => {
    const room = createFakeRoom();
    const host = await room.connectHost();
    room.clock.advance(80_000);
    await room.deliver(host, "ping");
    room.clock.advance(80_000);
    expect(room.freshRoom().hostOnline()).toBe(true);
    host.pongAt = room.clock.now().getTime();
    room.clock.advance(80_000);
    expect(room.freshRoom().hostOnline()).toBe(true);
    room.clock.advance(20_000);
    const viewer = await room.connectViewer();
    expect(viewer.take()[0]?.["hostOnline"]).toBe(false);
    expect(host.closeCode).toBe(4002);
  });

  test("records when the host was seen and survives a failing store", async () => {
    const working = createFakeRoom();
    await working.leave(await working.connectHost());
    expect(working.seen).toHaveLength(2);
    const broken = createFakeRoom({ machineSeen: () => Promise.reject(new Error("no database")) });
    const viewer = await broken.connectViewer();
    await broken.connectHost();
    expect(types(viewer)).toEqual(["server.ready", "server.presence"]);
    expect(broken.logs).toHaveLength(1);
  });

  test("reports the host's form factor on admission and leaves it alone afterwards", async () => {
    const room = createFakeRoom();
    await room.leave(await room.connectHost("mini"));
    await room.leave(await room.connectHost());
    const reported = room.seen.map(({ formFactor }) => formFactor);
    expect(reported).toEqual(["mini", undefined, undefined, undefined]);
  });

  test("ignores host messages for sessions nobody owns", async () => {
    const room = createFakeRoom();
    const host = await room.connectHost();
    const viewer = await room.connectViewer();
    viewer.take();
    await room.deliver(host, sessionOffer(randomId()));
    expect(viewer.take()).toEqual([]);
  });
});
