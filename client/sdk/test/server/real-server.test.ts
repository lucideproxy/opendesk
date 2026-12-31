import { afterAll, afterEach, beforeAll, beforeEach, expect, test } from "bun:test";
import {
  generateSigningKey,
  randomChallenge,
  signDescription,
  signGrant,
  signProjectToken,
} from "@opendesk/grants";
import type { ToHost } from "@opendesk/protocol";
import { contractEnvironment } from "../../../../server/core/test/contract/index.ts";
import { ApiClient } from "../../../../server/core/test/contract/support/client.ts";
import {
  addDevice,
  addProject,
  createDeviceUser,
  createHost,
  type Host,
  type Issuer,
  openPairing,
  pairHost,
  PASSWORD,
  projectClient,
  randomEmail,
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
import { claimPairing } from "../../src/pairing/index.ts";
import { prepareProjectPairing } from "../../src/server/index.ts";
import { ViewerSession } from "../../src/session/viewer-session.ts";
import { DEFAULT_TIMING } from "../../src/timing.ts";
import { FakePeerConnection } from "../unit/support/fake-peer.ts";
import { defineValue, openPage, type Page } from "../unit/support/page.ts";
import { useCodecs, Viewer } from "../unit/support/viewer.ts";

type Request = Extract<ToHost, { type: "session.request" }>;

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
  const peer = FakePeerConnection.created.at(-1);
  peer?.become("connected");
  peer?.openChannels();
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

test("a computer goes to the project user who previewed and confirmed it", async () => {
  const projectKey = await addProject(await signUp(server));
  const otherKey = await addProject(await signUp(server));
  const issuer = { key: projectKey.publicKey, kind: "project" as const };
  const host = await createHost(server);
  await openPairing(host);
  const prepare = async (sub: string) =>
    prepareProjectPairing(
      server.baseUrl,
      `Bearer ${await signProjectToken(projectKey, { aud: PUBLIC_ORIGIN, sub })}`,
      `${host.code.lookup}${host.code.secret}`,
    );
  const machinesOf = async (user: string) => {
    const { client } = await projectClient(server, projectKey, user);
    return (await client.get("/api/machines")).body;
  };

  const ada = await prepare("ada");
  const grace = await prepare("grace");
  expect(ada.machine).toEqual(host.identity);
  expect(await machinesOf("ada")).toEqual([]);
  expect(await machinesOf("grace")).toEqual([]);

  await expect(ada.claim({ key: otherKey.publicKey, kind: "project" })).rejects.toMatchObject({
    code: "unauthorized",
  });
  expect(await machinesOf("ada")).toEqual([]);

  expect(await ada.claim(issuer)).toEqual(host.identity);
  await expect(grace.claim(issuer)).rejects.toMatchObject({ code: "pairing-claimed" });
  await expect(ada.claim(issuer)).rejects.toMatchObject({ code: "pairing-claimed" });
  await expect(prepare("grace")).rejects.toMatchObject({ code: "pairing-not-found" });
  expect(await machinesOf("ada")).toMatchObject([{ id: host.machineId }]);
  expect(await machinesOf("grace")).toEqual([]);
});

test("a claim whose answer got lost still returns the computer", async () => {
  const projectKey = await addProject(await signUp(server));
  const host = await createHost(server);
  await openPairing(host);
  const proxy = Bun.serve({
    port: 0,
    hostname: "127.0.0.1",
    async fetch(request) {
      const { pathname } = new URL(request.url);
      const { method, headers } = request;
      const body = method === "POST" ? await request.text() : null;
      const answer = await fetch(new URL(pathname, server.baseUrl), { method, headers, body });
      return pathname.endsWith("/claim") ? new Response("", { status: 502 }) : answer;
    },
  });
  try {
    const { lookup, secret } = host.code;
    const token = await signProjectToken(projectKey, { aud: PUBLIC_ORIGIN, sub: "ada" });
    const claimed = await claimPairing({
      serverUrl: proxy.url,
      code: `${lookup}${secret}`,
      issuer: { key: projectKey.publicKey, kind: "project" },
      authorization: `Bearer ${token}`,
    });
    expect(claimed).toMatchObject(host.identity);
  } finally {
    await proxy.stop(true);
  }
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

test("a browser that only signed in connects until it signs out", async () => {
  const credentials = { email: randomEmail(), password: PASSWORD };
  const first = new ApiClient(server);
  const account = { name: "Ada", ...credentials };
  expect((await first.post("/api/auth/sign-up/email", account)).status).toBe(200);
  const host = await pairHost(server, await addDevice(first));
  const hostSocket = await connectHost(host);

  const second = new ApiClient(server);
  expect((await second.post("/api/auth/sign-in/email", credentials)).status).toBe(200);
  const viewer = view(host, await addDevice(second));
  const { browser } = await answerRequest(host, hostSocket);
  expect(browser?.label).toBe("Laptop");
  await viewer.reaches("connected");

  expect((await second.post("/api/auth/sign-out", {})).status).toBe(200);
  expect(await viewer.reaches("closed")).toEqual({ status: "closed", reason: "access-removed" });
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
