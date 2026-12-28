import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { generateSigningKey, randomId } from "@opendesk/grants";
import { Machine, type SignalingMessage } from "@opendesk/protocol";
import * as v from "valibot";
import { expectBody } from "../support/client.ts";
import { sessionAnswer, sessionOffer, sessionRequest } from "../support/messages.ts";
import {
  addProject,
  createDeviceUser,
  grantFor,
  type Issuer,
  pairHost,
  projectClient,
  proofOf,
  signUp,
} from "../support/people.ts";
import { openHost, openRoom, openViewer } from "../support/rooms.ts";
import { openSocket } from "../support/socket.ts";
import { COTURN_SECRET, COTURN_URLS, type Section } from "../support/server.ts";

async function readMachine({ client }: Issuer): Promise<Machine | undefined> {
  return expectBody(await client.get("/api/machines"), 200, v.array(Machine))[0];
}

export const signalingSection: Section = ({ describe, test }, server) => {
  describe("signaling rooms", () => {
    test("announces the host to viewers and the dashboard", async () => {
      const issuer = await createDeviceUser(server());
      const machine = await pairHost(server(), issuer);
      const { socket: viewer, ready } = await openViewer(server(), machine, issuer);
      assert.deepEqual(ready, {
        type: "server.ready",
        role: "viewer",
        machineId: machine.machineId,
        hostOnline: false,
        routes: ["coturn", "direct"],
        routeTimeoutMs: 4000,
      });

      const { socket: host, ready: hostReady } = await openHost(server(), machine);
      assert.equal(hostReady.role, "host");
      assert.deepEqual(hostReady.issuers, [issuer.key.publicKey]);
      assert.equal((await viewer.next("server.presence")).hostOnline, true);
      const online = await readMachine(issuer);
      assert.equal(online?.online, true);
      assert.ok(Math.abs((online.lastSeenAt ?? 0) - Date.now()) < 30_000);

      await host.close();
      assert.equal((await viewer.next("server.presence")).hostOnline, false);
      assert.equal((await readMachine(issuer))?.online, false);
      await viewer.close();
    });

    test("answers ping with pong", async () => {
      const { host, viewer } = await openRoom(server());
      for (const socket of [host, viewer]) {
        socket.sendRaw("ping");
        assert.equal(await socket.nextText(), "pong");
      }
    });

    test("tells the host the name of a signed-in browser in any script", async () => {
      const { issuer, machine, host } = await openRoom(server());
      const label = "Büro 电脑 🖥️";
      const body = { proof: await proofOf(issuer.key), label };
      assert.equal((await issuer.client.post("/api/devices", body)).status, 201);
      const { socket, grant } = await openViewer(server(), machine, issuer);
      socket.send(sessionRequest(grant, "coturn"));
      assert.equal((await host.next("session.request")).browser?.label, label);
    });

    test("only vouches for the key that is signed in", async () => {
      const { issuer, machine, host, viewer, grant } = await openRoom(server());
      const planted = await generateSigningKey();
      const forged = await grantFor(planted, machine.machineId);
      const replayed = await openSocket(server(), machine.machineId, "viewer", grant);
      for (const socket of [viewer, replayed.socket]) {
        socket.send(sessionRequest(forged, "coturn"));
        assert.equal((await socket.next("session.reject")).code, "unauthorized");
      }
      const own = sessionRequest(grant, "coturn");
      viewer.send(own);
      const forwarded = await host.next("session.request");
      assert.equal(forwarded.sessionId, own.sessionId);
      assert.equal(forwarded.browser?.key, issuer.key.publicKey);
    });

    test("never vouches for the users of a project", async () => {
      const key = await addProject(await signUp(server()));
      const customer = await projectClient(server(), key, "customer-1");
      const machine = await pairHost(server(), customer);
      const { socket: host } = await openHost(server(), machine);
      const { socket, grant } = await openViewer(server(), machine, customer);
      const browser = { key: customer.key.publicKey, label: "Forged", signedInAt: Date.now() };
      socket.send(sessionRequest(grant, "coturn", { browser }));
      assert.equal((await host.next("session.request")).browser, undefined);
    });

    test("hands both sides the same relay credentials", async () => {
      const { host, viewer, grant } = await openRoom(server());
      const forged = [{ urls: ["turn:evil.example"], username: "x", credential: "y" }];
      const request = sessionRequest(grant, "coturn", { iceServers: forged });
      viewer.send(request);

      const ice = await viewer.next("session.ice");
      const { sessionId, attempt, route, relayOnly } = ice;
      const expected = { sessionId: request.sessionId, attempt: 1, route: "coturn" };
      assert.deepEqual({ sessionId, attempt, route }, expected);
      assert.equal(relayOnly, true);
      const [relay] = ice.iceServers;
      assert.deepEqual(relay?.urls, COTURN_URLS);
      const username = relay.username ?? "";
      assert.match(username, /^\d+:[A-Za-z0-9_-]{43}$/);
      const signature = createHmac("sha1", COTURN_SECRET).update(username).digest("base64");
      assert.equal(relay.credential, signature);

      const forwarded = await host.next("session.request");
      const { browser, ...rest } = forwarded;
      assert.deepEqual(rest, { ...request, iceServers: ice.iceServers });
      assert.equal(browser?.label, "Laptop");
      assert.ok(Math.abs(Date.now() - browser.signedInAt) < 60_000);
      assert.equal(forwarded.video.cursor, "local");
    });

    test("relays a whole session unchanged in both directions", async () => {
      const { host, viewer, grant } = await openRoom(server());
      const request = sessionRequest(grant, "direct");
      const { sessionId } = request;
      viewer.send(request);
      assert.equal((await viewer.next("session.ice")).relayOnly, false);
      await host.next("session.request");

      const candidate = { type: "session.candidate", sessionId, attempt: 1 } as const;
      const local = { candidate: "candidate:1 1 udp 1 192.0.2.1 5 typ host", sdpMid: "0" };
      const fromHost: SignalingMessage[] = [
        sessionOffer(sessionId),
        { ...candidate, candidate: local },
        { ...candidate, candidate: null },
      ];
      const fromViewer: SignalingMessage[] = [
        sessionAnswer(sessionId),
        { ...candidate, candidate: local },
        { type: "session.end", sessionId, attempt: 1, code: "viewer-left" },
      ];
      for (const message of fromHost) {
        host.send(message);
        assert.deepEqual(await viewer.next(message.type as "session.offer"), message);
      }
      for (const message of fromViewer) {
        viewer.send(message);
        assert.deepEqual(await host.next(message.type as "session.answer"), message);
      }
      host.send(sessionOffer(sessionId));
      await host.expectNothingPending();
      await viewer.expectNothingPending();
    });

    test("caps how many relay credentials a machine has at once", async () => {
      const { issuer, machine, host, viewer, grant } = await openRoom(server());
      const others = await Promise.all([1, 2, 3].map(() => openViewer(server(), machine, issuer)));
      const viewers = [{ socket: viewer, grant }, ...others];
      for (const { socket, grant: own } of viewers) {
        socket.send(sessionRequest(own, "coturn"));
        await socket.next("session.ice");
        await host.next("session.request");
      }
      const { socket: fifth, grant: own } = await openViewer(server(), machine, issuer);
      fifth.send(sessionRequest(own, "coturn"));
      assert.equal((await fifth.next("server.error")).code, "relay-limit");
      await viewer.close();
      await host.expectNothingPending();
      fifth.send(sessionRequest(own, "coturn"));
      await fifth.next("session.ice");
    });

    test("moves on to the next route with a higher attempt", async () => {
      const { host, viewer, grant } = await openRoom(server());
      const first = sessionRequest(grant, "cloudflare");
      const { sessionId } = first;
      viewer.send(first);
      const refusal = await viewer.next("server.error");
      assert.equal(refusal.code, "route-unavailable");
      assert.equal(refusal.sessionId, sessionId);
      assert.equal(refusal.attempt, 1);
      for (const [attempt, route] of [
        [2, "coturn"],
        [3, "direct"],
      ] as const) {
        viewer.send(sessionRequest(grant, route, { sessionId, attempt }));
        assert.equal((await viewer.next("session.ice")).attempt, attempt);
        assert.equal((await host.next("session.request")).attempt, attempt);
      }
      viewer.send(sessionRequest(grant, "coturn", { sessionId, attempt: 3 }));
      const repeated = await viewer.next("server.error");
      assert.equal(repeated.code, "bad-message");
      assert.equal(repeated.attempt, 3);
      await host.expectNothingPending();
    });

    test("reports an offline host and invalid messages", async () => {
      const issuer = await createDeviceUser(server());
      const machine = await pairHost(server(), issuer);
      const { socket: viewer, grant } = await openViewer(server(), machine, issuer);
      viewer.send(sessionRequest(grant, "direct"));
      assert.equal((await viewer.next("server.error")).code, "host-offline");
      for (const text of ["{", "{}", JSON.stringify(sessionOffer(randomId()))]) {
        viewer.sendRaw(text);
        assert.equal((await viewer.next("server.error")).code, "bad-message");
      }
    });

    test("closes sockets that send oversized or binary messages", async () => {
      const { host, viewer } = await openRoom(server());
      viewer.sendRaw("x".repeat(131_073));
      assert.equal(await viewer.closeCode(), 1009);
      host.sendRaw(new Uint8Array([1, 2, 3]));
      assert.equal(await host.closeCode(), 1003);
    });

    test("keeps viewers out of each other's sessions", async () => {
      const { issuer, machine, host, viewer, grant } = await openRoom(server());
      const { socket: other, grant: otherGrant } = await openViewer(server(), machine, issuer);
      const request = sessionRequest(grant, "direct");
      const { sessionId } = request;
      viewer.send(request);
      await viewer.next("session.ice");
      await host.next("session.request");

      other.send(sessionAnswer(sessionId));
      other.send({ type: "session.end", sessionId, attempt: 1, code: "viewer-left" });
      other.send(sessionRequest(otherGrant, "direct", { sessionId, attempt: 2 }));
      assert.equal((await other.next("server.error")).code, "bad-message");
      await host.expectNothingPending();

      const offer = sessionOffer(sessionId);
      host.send(offer);
      assert.deepEqual(await viewer.next("session.offer"), offer);
      await other.expectNothingPending();
    });

    test("replaces an older host connection without a presence flap", async () => {
      const { machine, host, viewer } = await openRoom(server());
      const { socket: newer } = await openHost(server(), machine);
      assert.equal(await host.closeCode(), 4000);
      assert.equal((await viewer.next("server.presence")).hostOnline, true);
      await viewer.expectNothingPending();
      await newer.expectNothingPending();
    });
  });
};
