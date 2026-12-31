import assert from "node:assert/strict";
import {
  generateSigningKey,
  proveClaim,
  proveHost,
  randomId,
  type SigningKey,
  signGrant,
  signHostToken,
  signKeyProof,
  signProjectToken,
  type TokenTiming,
} from "@opendesk/grants";
import {
  ClaimPairingResponse,
  CreatePairingResponse,
  Device,
  type IssuerKind,
  Project,
  randomPairingCode,
} from "@opendesk/protocol";
import * as v from "valibot";
import { ApiClient, expectBody, type Reply } from "./client.ts";
import { type ContractServer, PUBLIC_ORIGIN } from "./server.ts";

export const PASSWORD = "correct horse battery staple";

export type Issuer = { client: ApiClient; key: SigningKey; kind: IssuerKind; subject?: string };
export type Host = Awaited<ReturnType<typeof createHost>>;

export function randomEmail(): string {
  return `${randomId().toLowerCase()}@example.com`;
}

export async function signUp(server: ContractServer): Promise<ApiClient> {
  const client = new ApiClient(server);
  const account = { name: "Ada", email: randomEmail(), password: PASSWORD };
  const reply = await client.post("/api/auth/sign-up/email", account);
  assert.equal(reply.status, 200, JSON.stringify(reply.body));
  return client;
}

export function proofOf(key: SigningKey, origin = PUBLIC_ORIGIN): Promise<string> {
  return signKeyProof(key, origin);
}

export async function addDevice(client: ApiClient): Promise<Issuer> {
  const key = await generateSigningKey();
  const body = { proof: await proofOf(key), label: "Laptop" };
  expectBody(await client.post("/api/devices", body), 201, Device);
  return { client, key, kind: "device" };
}

export async function signInElsewhere(
  server: ContractServer,
  client: ApiClient,
): Promise<ApiClient> {
  const Session = v.object({ user: v.object({ email: v.string() }) });
  const { user } = expectBody(await client.get("/api/auth/get-session"), 200, Session);
  const elsewhere = new ApiClient(server);
  const account = { email: user.email, password: PASSWORD };
  const reply = await elsewhere.post("/api/auth/sign-in/email", account);
  assert.equal(reply.status, 200, JSON.stringify(reply.body));
  return elsewhere;
}

export async function addBrowser(server: ContractServer, client: ApiClient): Promise<Issuer> {
  return addDevice(await signInElsewhere(server, client));
}

export async function createDeviceUser(server: ContractServer): Promise<Issuer> {
  return addDevice(await signUp(server));
}

export async function addProject(owner: ApiClient): Promise<SigningKey> {
  const key = await generateSigningKey();
  const body = { proof: await proofOf(key), name: "Embed" };
  expectBody(await owner.post("/api/projects", body), 201, Project);
  return key;
}

export async function projectClient(
  server: ContractServer,
  key: SigningKey,
  user: string,
  audience = PUBLIC_ORIGIN,
): Promise<Issuer> {
  const token = await signProjectToken(key, { aud: audience, sub: user });
  const headers = { authorization: `Bearer ${token}`, origin: "https://elsewhere.example" };
  return { client: new ApiClient(server, headers), key, kind: "project", subject: user };
}

export async function createHost(server: ContractServer, machineId = randomId()) {
  const key = await generateSigningKey();
  const code = randomPairingCode();
  const identity = {
    machineId,
    hostKey: key.publicKey,
    name: "Studio Mac",
    platform: "macos" as const,
  };
  const pairingRequest = {
    ...identity,
    lookup: code.lookup,
    hostProof: await proveHost(code, identity),
  };
  return {
    key,
    code,
    identity,
    machineId,
    pairingRequest,
    client: new ApiClient(server),
    token: (audience = PUBLIC_ORIGIN, timing?: TokenTiming) =>
      signHostToken(key, { aud: audience, mid: machineId }, timing),
  };
}

export async function requestPairing(
  host: Host,
  { body = {}, token }: { body?: object; token?: string | null } = {},
): Promise<Reply> {
  const bearer = token === undefined ? await host.token() : token;
  return host.client.request("POST", "/api/pairings", {
    body: { ...host.pairingRequest, ...body },
    ...(bearer !== null && { headers: { authorization: `Bearer ${bearer}` } }),
  });
}

export async function openPairing(host: Host) {
  return expectBody(await requestPairing(host), 201, CreatePairingResponse);
}

export async function claimPairing(host: Host, issuer: Issuer, pairingId: string): Promise<Reply> {
  const issuerKey = issuer.key.publicKey;
  const { machineId, identity, code } = host;
  const claimProof = await proveClaim(code, {
    machineId,
    hostKey: identity.hostKey,
    issuerKey,
    issuerKind: issuer.kind,
  });
  const body = { issuerKey, issuerKind: issuer.kind, claimProof };
  return issuer.client.post(`/api/pairings/${pairingId}/claim`, body);
}

export async function pairHost(server: ContractServer, issuer: Issuer): Promise<Host> {
  const host = await createHost(server);
  const { pairingId } = await openPairing(host);
  expectBody(await claimPairing(host, issuer, pairingId), 200, ClaimPairingResponse);
  return host;
}

export async function grantFor(
  issuer: SigningKey,
  machineId: string,
  { subject = "viewer-1", ...timing }: TokenTiming & { subject?: string } = {},
): Promise<string> {
  const viewer = await generateSigningKey();
  const claims = { sub: subject, aud: machineId, vk: viewer.publicKey };
  return signGrant(issuer, { ...claims, perm: ["view", "control"] }, timing);
}
