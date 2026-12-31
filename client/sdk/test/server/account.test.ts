import { afterAll, afterEach, beforeAll, beforeEach, expect, test } from "bun:test";
import { generateSigningKey, proveHost, verifyGrant } from "@opendesk/grants";
import type { ToHost } from "@opendesk/protocol";
import { contractEnvironment } from "../../../../server/core/test/contract/index.ts";
import { ApiClient } from "../../../../server/core/test/contract/support/client.ts";
import {
  addDevice,
  createHost,
  openPairing,
  type Host,
  pairHost,
  PASSWORD,
  randomEmail,
} from "../../../../server/core/test/contract/support/people.ts";
import {
  type ContractServer,
  PUBLIC_ORIGIN,
} from "../../../../server/core/test/contract/support/server.ts";
import { openSocket } from "../../../../server/core/test/contract/support/socket.ts";
import { startBunServer } from "../../../../server/core/test/support/bun-server.ts";
import type { Account, Session } from "../../src/account/index.ts";
import { AccountApi, type Fetch } from "../../src/account/api.ts";
import { ServerAccountClient } from "../../src/account/client.ts";
import { type Device, StoredDevice } from "../../src/device/device.ts";
import { FakePeerConnection } from "../unit/support/fake-peer.ts";
import { defineValue, openPage, type Page } from "../unit/support/page.ts";
import { until } from "../unit/support/until.ts";
import { useCodecs } from "../unit/support/viewer.ts";

const LABEL = "Wall display";
const NativeSocket = globalThis.WebSocket;

let server: ContractServer;
let browsers = 0;
let page: Page;
let sessions: Session[];

class LocalSocket extends NativeSocket {
  constructor(url: URL, protocols: string[]) {
    super(
      new URL(`${url.pathname}${url.search}`, server.baseUrl.replace(/^http/, "ws")),
      protocols,
    );
  }
}

beforeAll(async () => {
  server = await startBunServer(contractEnvironment);
});
afterAll(() => server.stop());
beforeEach(() => {
  sessions = [];
  page = openPage();
  FakePeerConnection.reset();
  defineValue(globalThis, "RTCPeerConnection", FakePeerConnection);
  defineValue(globalThis, "WebSocket", LocalSocket);
  useCodecs([
    { mimeType: "video/H264", sdpFmtpLine: "packetization-mode=1;profile-level-id=42e01f" },
  ]);
});
afterEach(() => {
  for (const session of sessions) session.close();
  defineValue(globalThis, "WebSocket", NativeSocket);
  page.restore();
});

function cookieFetch(origin = PUBLIC_ORIGIN): Fetch {
  const cookies = new Map<string, string>();
  browsers += 1;
  const address = Object.entries(server.clientHeaders(`10.0.0.${browsers}`));
  return async (url, init) => {
    const headers = new Headers(init.headers);
    headers.set("origin", origin);
    for (const [name, value] of address) headers.set(name, value);
    headers.set("cookie", Array.from(cookies, ([name, value]) => `${name}=${value}`).join("; "));
    const response = await fetch(new URL(url.pathname, server.baseUrl), { ...init, headers });
    for (const line of response.headers.getSetCookie()) {
      const [, name = "", value = ""] = /^([^=]+)=([^;]*)/.exec(line) ?? [];
      cookies.set(name, value);
    }
    return response;
  };
}

async function openTestDevice(userId: string): Promise<Device> {
  return StoredDevice.create(userId, await generateSigningKey());
}

function clientWith(fetch: Fetch): ServerAccountClient {
  return new ServerAccountClient(
    new AccountApi(new URL(PUBLIC_ORIGIN), fetch),
    LABEL,
    openTestDevice,
  );
}

async function signUpWithHost() {
  const credentials = { email: randomEmail(), password: PASSWORD };
  const owner = new ApiClient(server);
  const created = await owner.post("/api/auth/sign-up/email", { name: "Ada", ...credentials });
  expect(created.status).toBe(200);
  return { credentials, owner, host: await pairHost(server, await addDevice(owner)) };
}

test("a custom viewer adds only the verified host and only on approval", async () => {
  const { credentials } = await signUpWithHost();
  const host = await createHost(server);
  const code = { lookup: host.code.lookup, secret: "a".repeat(43) };
  host.pairingRequest.hostProof = await proveHost(code, host.identity);
  await openPairing(host);
  const account = await clientWith(cookieFetch()).signIn(credentials);
  expect(await account.getRelayUsage()).toMatchObject({ reservedSeconds: 0, limitSeconds: null });
  const fragment = "#login=" + code.lookup + "." + code.secret;
  const request = await account.previewComputer(fragment);
  expect(request.machine).toEqual(host.identity);
  expect((await account.listMachines()).some((machine) => machine.id === host.machineId)).toBe(
    false,
  );
  const cancel = new AbortController();
  const cancelled = await account.previewComputer(fragment, { signal: cancel.signal });
  cancel.abort();
  await expect(cancelled.approve()).rejects.toMatchObject({ name: "AbortError" });
  expect(await request.approve()).toEqual(host.identity);
  expect((await account.listMachines()).some((machine) => machine.id === host.machineId)).toBe(
    true,
  );
  await account.signOut();
  await expect(request.approve()).rejects.toMatchObject({ code: "unauthorized" });
});

test("switching accounts in another tab cannot redirect a computer approval", async () => {
  const first = await signUpWithHost();
  const second = await signUpWithHost();
  const host = await createHost(server);
  const code = { lookup: host.code.lookup, secret: "b".repeat(43) };
  host.pairingRequest.hostProof = await proveHost(code, host.identity);
  await openPairing(host);
  const fragment = "#login=" + code.lookup + "." + code.secret;
  const firstTab = cookieFetch();
  const secondTab = cookieFetch();
  let current = firstTab;
  const client = clientWith((url, init) => current(url, init));
  const account = await client.signIn(first.credentials);
  const pending = await account.previewComputer(fragment);
  const before = (await second.owner.get("/api/devices")).body;
  current = secondTab;
  const other = await client.signIn(second.credentials);
  expect(other.user.id).not.toBe(account.user.id);
  await expect(account.previewComputer(fragment)).rejects.toMatchObject({ code: "unauthorized" });
  await expect(pending.approve()).rejects.toMatchObject({ code: "unauthorized" });
  expect((await second.owner.get("/api/devices")).body).toEqual(before);

  current = firstTab;
  const device = await account.registerBrowser();
  const proof = await device.proveKey(PUBLIC_ORIGIN);
  expect((await second.owner.post("/api/devices", { proof, label: LABEL })).status).toBe(201);
  current = secondTab;
  await expect(pending.approve()).rejects.toMatchObject({ code: "unauthorized" });
  expect((await other.listMachines()).map(({ id }) => id)).toEqual([second.host.machineId]);
  current = firstTab;
  expect(await pending.approve()).toEqual(host.identity);
});

test("switching accounts in another tab leaves the other account alone", async () => {
  const first = await signUpWithHost();
  const second = await signUpWithHost();
  const firstTab = cookieFetch();
  const secondTab = cookieFetch();
  let current = firstTab;
  const client = clientWith((url, init) => current(url, init));
  const account = await client.signIn(first.credentials);
  current = secondTab;
  const other = await client.signIn(second.credentials);
  const { machineId } = second.host;
  for (const attempt of [
    () => account.listMachines(),
    () => account.getRelayUsage(),
    () => account.renameMachine(machineId, "Taken"),
    () => account.endSessions(machineId),
    () => account.removeMachine(machineId),
    () => account.signOut(),
  ]) {
    await expect(attempt()).rejects.toMatchObject({ code: "unauthorized" });
  }
  expect((await client.getAccount())?.user).toEqual(other.user);
  expect(await other.listMachines()).toMatchObject([{ id: machineId, name: "Studio Mac" }]);

  current = firstTab;
  expect((await account.listMachines()).map(({ id }) => id)).toEqual([first.host.machineId]);
  await account.signOut();
  expect(await client.getAccount()).toBeNull();
});

test("signing out succeeds when the sign-in already ended elsewhere", async () => {
  const { credentials } = await signUpWithHost();
  const fetch = cookieFetch();
  const account = await clientWith(fetch).signIn(credentials);
  await (await clientWith(fetch).getAccount())?.signOut();
  await account.signOut();
  await expect(account.listMachines()).rejects.toMatchObject({ code: "unauthorized" });
});

function open(account: Account, host: Host, viewOnly?: boolean): Session {
  const session = account.connect(
    { id: host.machineId, hostKey: host.key.publicKey },
    { video: page.video, input: page.surface, viewOnly },
  );
  sessions.push(session);
  return session;
}

test("signs in, comes back to the same sign-in and signs out", async () => {
  const { credentials } = await signUpWithHost();
  const client = clientWith(cookieFetch());
  expect(await client.getServerConfig()).toMatchObject({ name: "Contract Desk", signup: true });
  expect(await client.getAccount()).toBeNull();
  await expect(client.signIn({ ...credentials, password: "not this one" })).rejects.toMatchObject({
    code: "invalid-credentials",
  });
  const account = await client.signIn(credentials);
  expect(account.user).toMatchObject({ name: "Ada", email: credentials.email.toLowerCase() });
  expect((await client.getAccount())?.user).toEqual(account.user);
  await account.signOut();
  expect(await client.getAccount()).toBeNull();
});

test("lists, renames and removes the account's computers only", async () => {
  const { credentials, host } = await signUpWithHost();
  const stranger = await signUpWithHost();
  const account = await clientWith(cookieFetch()).signIn(credentials);
  expect(await account.listMachines()).toMatchObject([
    { id: host.machineId, hostKey: host.key.publicKey, online: false },
  ]);
  expect((await account.renameMachine(host.machineId, "Desk")).name).toBe("Desk");
  await expect(account.removeMachine(stranger.host.machineId)).rejects.toMatchObject({
    code: "not-found",
  });
  await account.removeMachine(host.machineId);
  expect(await account.listMachines()).toEqual([]);
});

test("refuses a page on another origin", async () => {
  const { credentials } = await signUpWithHost();
  const client = clientWith(cookieFetch("https://elsewhere.example"));
  await expect(client.signIn(credentials)).rejects.toMatchObject({ code: "forbidden" });
});

test("registers the browser once and connects with a grant the host can check", async () => {
  const { credentials, owner, host } = await signUpWithHost();
  const { socket } = await openSocket(server, host.machineId, "host", await host.token());
  const account = await clientWith(cookieFetch()).signIn(credentials);
  const [device, again] = await Promise.all([account.registerBrowser(), account.registerBrowser()]);
  expect(again).toBe(device);
  expect((await owner.get("/api/devices")).body).toContainEqual(
    expect.objectContaining({ key: device.publicKey, label: LABEL }),
  );

  for (const [viewOnly, perm] of [
    [false, ["view", "control"]],
    [true, ["view"]],
  ] as const) {
    const session = open(account, host, viewOnly);
    let request: ToHost;
    do request = JSON.parse(await socket.nextText()) as ToHost;
    while (request.type !== "session.request");
    const claims = await verifyGrant(request.grant, device.publicKey, host.machineId);
    expect(claims).toMatchObject({ sub: account.user.id, perm });
    expect(request.browser).toMatchObject({ key: device.publicKey, label: LABEL });
    session.close();
  }
  await socket.close();
});

test("tells why a session could not start after the sign-in ended elsewhere", async () => {
  const { credentials, host } = await signUpWithHost();
  const fetch = cookieFetch();
  const account = await clientWith(fetch).signIn(credentials);
  await (await clientWith(fetch).getAccount())?.signOut();
  const session = open(account, host);
  const failures: unknown[] = [];
  session.on("error", (error) => failures.push(error.cause));
  await until(() => session.state.status === "closed" || null, "the session to close");
  expect(session.state).toEqual({ status: "closed", reason: "grant-failed" });
  expect(failures).toEqual([expect.objectContaining({ code: "unauthorized" })]);
});
