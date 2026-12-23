import { afterEach, beforeEach, expect, test } from "bun:test";
import {
  fromBase64Url,
  signingKeyFromSeed,
  verifyEnrollment,
  verifyGrant,
  verifyKeyProof,
} from "@dididesk/grants";
import type { FromViewer, Route, ToViewer } from "@dididesk/protocol";
import { type Device, StoredDevice } from "../../src/device/device.ts";
import { enrollDevice } from "../../src/device/enrollment.ts";
import { FakeSocket } from "./support/fake-socket.ts";
import { fingerprints, identities, recovery } from "./support/fixtures.ts";
import { MemoryStore } from "./support/memory-store.ts";
import { defineValue } from "./support/page.ts";

type Request = Extract<FromViewer, { type: "session.request" }>;

const { machineId } = recovery;
const { hostKey } = recovery.enrolled;
const originalSocket = globalThis.WebSocket;

let device: Device;
let requests: Request[];
let hostOnline: boolean;
let routes: Route[];
let answer: (request: Request) => ToViewer | null;

function enrolled(request: Request, change: { hostKey?: string } = {}): ToViewer {
  const { sessionId } = request;
  return { type: "session.enrolled", sessionId, hostKey, proof: recovery.enrolledProof, ...change };
}

beforeEach(async () => {
  const key = await signingKeyFromSeed(fromBase64Url(identities.device.seed));
  device = await StoredDevice.create("user-1", key, new MemoryStore());
  requests = [];
  hostOnline = true;
  routes = ["cloudflare", "direct"];
  answer = (request) => enrolled(request);
  FakeSocket.reset();
  defineValue(globalThis, "WebSocket", FakeSocket);
  FakeSocket.onOpen = (socket) => {
    socket.onSent = (message) => {
      if (message.type !== "session.request") return;
      requests.push(message);
      const reply = answer(message);
      if (reply) queueMicrotask(() => socket.deliver(reply));
    };
    socket.accept();
    socket.deliver({
      type: "server.ready",
      role: "viewer",
      machineId,
      hostOnline,
      routes,
      routeTimeoutMs: 4000,
    });
  };
});
afterEach(() => defineValue(globalThis, "WebSocket", originalSocket));

function enroll(recoveryCode = recovery.code) {
  return enrollDevice({
    device,
    serverUrl: "https://desk.example.com",
    machineId,
    recoveryCode,
    label: "Work laptop",
  });
}

test("enrolls with the shared vectors and pins the proven host key", async () => {
  expect(await enroll()).toEqual({ hostKey });
  expect(await device.hostKey(machineId)).toBe(hostKey);
  const [request] = requests;
  if (!request?.enrollment) throw new Error("no enrollment was sent");
  expect(await verifyEnrollment(request.enrollment, recovery.publicKey, machineId)).toMatchObject({
    dk: identities.device.publicKey,
    label: "Work laptop",
  });
  expect(await verifyGrant(request.grant, identities.device.publicKey, machineId)).toMatchObject({
    sub: "user-1",
    perm: ["view", "control"],
  });
  expect(FakeSocket.opened[0]?.sent.at(-1)).toMatchObject({
    type: "session.end",
    code: "viewer-left",
  });
  expect(FakeSocket.opened[0]?.readyState).toBe(FakeSocket.CLOSED);
});

test("never sends the recovery code", async () => {
  await enroll();
  const sent = JSON.stringify(requests);
  expect(sent).not.toContain(recovery.code);
  expect(sent).not.toContain(recovery.secret);
});

test("does not pin a host key the server swapped", async () => {
  answer = (request) => enrolled(request, { hostKey: identities.stranger.publicKey });
  await expect(enroll()).rejects.toMatchObject({ code: "tampered" });
  expect(await device.hostKey(machineId)).toBeNull();
  expect(FakeSocket.opened[0]?.readyState).toBe(FakeSocket.CLOSED);
});

test("does not trust an answer made for another recovery code", async () => {
  await expect(enroll("0024H-36H2N-CSVRH-6DAQF-6DVVR-0")).rejects.toMatchObject({
    code: "tampered",
  });
  expect(await device.hostKey(machineId)).toBeNull();
});

test("rejects an incomplete code without contacting the server", async () => {
  await expect(enroll("0024H")).rejects.toMatchObject({ code: "invalid-code" });
  expect(FakeSocket.opened).toEqual([]);
});

test("prefers the direct route and moves on when the server refuses one", async () => {
  answer = (request) => {
    if (request.route !== "direct") return enrolled(request);
    const { sessionId } = request;
    return { type: "server.error", code: "route-unavailable", message: "no", sessionId };
  };
  await enroll();
  expect(requests.map(({ route, attempt }) => [route, attempt])).toEqual([
    ["direct", 1],
    ["cloudflare", 2],
  ]);
});

test("passes on the host's refusal", async () => {
  answer = ({ sessionId, attempt }) => ({
    type: "session.reject",
    sessionId,
    attempt,
    code: "unauthorized",
  });
  await expect(enroll()).rejects.toMatchObject({ code: "unauthorized" });
});

test("reports access that was removed while enrolling", async () => {
  answer = ({ sessionId }) => ({
    type: "session.end",
    sessionId,
    attempt: 7,
    code: "access-removed",
  });
  await expect(enroll()).rejects.toMatchObject({ code: "access-removed" });
});

test("fails when the host is offline", async () => {
  hostOnline = false;
  await expect(enroll()).rejects.toMatchObject({ code: "host-offline" });
  expect(requests).toEqual([]);
});

test("ignores answers for another session", async () => {
  answer = (request) => {
    FakeSocket.opened[0]?.deliver(
      enrolled({ ...request, sessionId: "other_session_0123" }, { hostKey: device.publicKey }),
    );
    return enrolled(request);
  };
  expect(await enroll()).toEqual({ hostKey });
});

test("shows the fingerprint the host shows for the same key", () => {
  const shared = fingerprints.find(({ publicKey }) => publicKey === device.publicKey);
  expect(shared).toBeDefined();
  expect(device.fingerprint).toBe(shared?.fingerprint ?? "");
});

test("proves its key to one server only", async () => {
  for (const url of ["https://desk.example.com", new URL("https://desk.example.com/app/")]) {
    const proof = await device.proveKey(url);
    expect(await verifyKeyProof(proof, "https://desk.example.com")).toBe(device.publicKey);
    expect(await verifyKeyProof(proof, "https://other.example.com")).toBeNull();
  }
  await expect(device.proveKey("desk.example.com")).rejects.toMatchObject({
    code: "invalid-options",
  });
});
