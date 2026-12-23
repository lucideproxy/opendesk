import { afterAll, afterEach, beforeAll, beforeEach, expect, test } from "bun:test";
import {
  deriveRecoveryKeys,
  generateSigningKey,
  proveEnrolled,
  randomChallenge,
  signDescription,
  signGrant,
  signProjectToken,
  verifyEnrollment,
} from "@dididesk/grants";
import { encodeRecoveryCode, type FromViewer, type ToHost } from "@dididesk/protocol";
import { contractEnvironment } from "../../../../server/core/test/contract/index.ts";
import {
  addProject,
  createDeviceUser,
  createHost,
  type Host,
  type Issuer,
  openPairing,
  pairHost,
  signUp,
} from "../../../../server/core/test/contract/support/people.ts";
import {
  type ContractServer,
  PUBLIC_ORIGIN,
} from "../../../../server/core/test/contract/support/server.ts";
import {
  openSocket,
  type SignalingSocket,
} from "../../../../server/core/test/contract/support/socket.ts";
import { startBunServer } from "../../../../server/core/test/support/bun-server.ts";
import { StoredDevice } from "../../src/device/device.ts";
import { enrollDevice } from "../../src/device/enrollment.ts";
import { claimPairing } from "../../src/pairing/index.ts";
import { ViewerSession } from "../../src/session/viewer-session.ts";
import { DEFAULT_TIMING } from "../../src/timing.ts";
import { FakePeerConnection } from "../unit/support/fake-peer.ts";
import { MemoryStore } from "../unit/support/memory-store.ts";
import { defineValue, openPage, type Page } from "../unit/support/page.ts";
import { useCodecs, Viewer } from "../unit/support/viewer.ts";

type Request = Extract<FromViewer, { type: "session.request" }>;

const SDP = "v=0\r\na=fingerprint:sha-256 HOST\r\n";

let server: ContractServer;
let page: Page;
let viewers: Viewer[];
beforeAll(async () => {
  server = await startBunServer(contractEnvironment);
});
afterAll(() => server.stop());
beforeEach(() => {
  viewers = [];
  page = openPage();
  FakePeerConnection.reset();
  defineValue(globalThis, "RTCPeerConnection", FakePeerConnection);
  useCodecs([
    { mimeType: "video/H264", sdpFmtpLine: "packetization-mode=1;profile-level-id=42e01f" },
  ]);
});
afterEach(() => {
  for (const { session } of viewers) session.close();
  page.restore();
});

async function connectHost(host: Host): Promise<SignalingSocket> {
  const { socket } = await openSocket(server, host.machineId, "host", await host.token());
  return socket;
}

async function nextOf<Type extends ToHost["type"]>(
  socket: SignalingSocket,
  type: Type,
): Promise<Extract<ToHost, { type: Type }>> {
  for (;;) {
    const message = JSON.parse(await socket.nextText()) as ToHost;
    if (message.type === type) return message as Extract<ToHost, { type: Type }>;
  }
}

async function answerRequest(host: Host, socket: SignalingSocket): Promise<Request> {
  const request = await nextOf(socket, "session.request");
  const { sessionId, attempt, challenge } = request;
  const { machineId } = host;
  const identity = { kind: "offer" as const, machineId, sessionId, attempt };
  const signature = await signDescription(host.key, { ...identity, challenge, sdp: SDP });
  socket.send({
    type: "session.offer",
    sessionId,
    attempt,
    sdp: SDP,
    challenge: randomChallenge(),
    signature,
  });
  await nextOf(socket, "session.answer");
  FakePeerConnection.created.at(-1)?.become("connected");
  return request;
}

function view(host: Host, issuer: Issuer): Viewer {
  const { machineId, key } = host;
  const session = new ViewerSession(
    {
      serverUrl: server.baseUrl,
      machineId,
      hostKey: key.publicKey,
      video: page.video,
      input: page.surface,
      getGrant: ({ viewerKey }) =>
        signGrant(issuer.key, { sub: "ada", aud: machineId, vk: viewerKey, perm: ["view"] }),
    },
    DEFAULT_TIMING,
  );
  const viewer = new Viewer(session);
  viewers.push(viewer);
  return viewer;
}

test("a backend claims a computer with its project token", async () => {
  const projectKey = await addProject(await signUp(server));
  const host = await createHost(server);
  await openPairing(host);
  const { lookup, secret } = host.code;
  const options = {
    serverUrl: server.baseUrl,
    code: `${lookup}${secret}`,
    issuer: { key: projectKey.publicKey, kind: "project" as const },
  };
  await expect(claimPairing({ ...options, authorization: "Bearer a.b.c" })).rejects.toMatchObject({
    code: "unauthorized",
  });
  const token = await signProjectToken(projectKey, { aud: PUBLIC_ORIGIN, sub: "ada" });
  const authorization = `Bearer ${token}`;
  expect(await claimPairing({ ...options, authorization })).toMatchObject(host.identity);
  await expect(claimPairing({ ...options, authorization })).rejects.toMatchObject({
    code: "pairing-not-found",
  });
});

test("a viewer connects, comes back after a drop and stops when access is removed", async () => {
  const issuer = await createDeviceUser(server);
  const host = await pairHost(server, issuer);
  const hostSocket = await connectHost(host);
  const viewer = view(host, issuer);
  const first = await answerRequest(host, hostSocket);
  expect(first.video.cursor).toBe("local");
  expect(first.iceServers).toBeDefined();
  expect((await viewer.reaches("connected")).route).toBe(first.route);
  const policy = FakePeerConnection.created[0]?.configuration.iceTransportPolicy;
  expect(policy).toBe(first.route === "direct" ? "all" : "relay");

  FakePeerConnection.created.at(-1)?.become("failed");
  const second = await answerRequest(host, hostSocket);
  expect(second.sessionId).not.toBe(first.sessionId);
  expect(second.grant).not.toBe(first.grant);
  await viewer.reaches("connected");

  await issuer.client.delete(`/api/devices/${issuer.key.publicKey}`);
  expect(await viewer.reaches("closed")).toEqual({ status: "closed", reason: "access-removed" });
  await hostSocket.close();
});

test("a viewer stops when a site disconnects everyone", async () => {
  const issuer = await createDeviceUser(server);
  const host = await pairHost(server, issuer);
  const hostSocket = await connectHost(host);
  const viewer = view(host, issuer);
  const { sessionId, attempt } = await answerRequest(host, hostSocket);
  await viewer.reaches("connected");
  await issuer.client.delete(`/api/machines/${host.machineId}/sessions`);
  await nextOf(hostSocket, "server.disconnect");
  hostSocket.send({ type: "session.end", sessionId, attempt, code: "access-removed" });
  expect(await viewer.reaches("closed")).toEqual({ status: "closed", reason: "access-removed" });
  expect(viewer.errors.map(({ code }) => code)).toEqual(["access-removed"]);
  await hostSocket.close();
});

test("a viewer hears that the host is offline", async () => {
  const issuer = await createDeviceUser(server);
  const host = await pairHost(server, issuer);
  expect((await view(host, issuer).reaches("closed")).reason).toBe("host-offline");
});

test("a new browser enrolls with the recovery code", async () => {
  const owner = await createDeviceUser(server);
  const host = await pairHost(server, owner);
  const hostSocket = await connectHost(host);
  const { machineId } = host;
  const secret = crypto.getRandomValues(new Uint8Array(16));
  const recovery = await deriveRecoveryKeys(secret, machineId);
  const device = await StoredDevice.create("ada", await generateSigningKey(), new MemoryStore());
  const registration = { proof: await device.proveKey(PUBLIC_ORIGIN), label: "Laptop" };
  expect(await owner.client.post("/api/devices", registration)).toMatchObject({
    status: 201,
    body: { key: device.publicKey },
  });
  const enrolling = enrollDevice({
    device,
    serverUrl: server.baseUrl,
    machineId,
    recoveryCode: encodeRecoveryCode(secret),
    label: "Laptop",
  });
  const { sessionId, enrollment = "" } = await nextOf(hostSocket, "session.request");
  const claims = await verifyEnrollment(enrollment, recovery.signingKey.publicKey, machineId);
  expect(claims?.dk).toBe(device.publicKey);
  const hostKey = host.key.publicKey;
  const proof = await proveEnrolled(recovery.macKey, {
    machineId,
    hostKey,
    deviceKey: device.publicKey,
  });
  hostSocket.send({ type: "session.enrolled", sessionId, hostKey, proof });
  expect(await enrolling).toEqual({ hostKey });
  expect(await nextOf(hostSocket, "session.end")).toMatchObject({ code: "viewer-left" });
  await hostSocket.close();
});

test("a stranger's grant never reaches the host", async () => {
  const issuer = await createDeviceUser(server);
  const host = await pairHost(server, issuer);
  const hostSocket = await connectHost(host);
  const stranger = { ...issuer, key: await generateSigningKey() };
  expect((await view(host, stranger).reaches("closed")).reason).toBe("server-unreachable");
  await hostSocket.expectNothingPending();
  await hostSocket.close();
});
