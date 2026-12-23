import {
  generateSigningKey,
  proveClaim,
  proveHost,
  randomId,
  signGrant,
  signHostToken,
  signKeyProof,
} from "@dididesk/grants";
import { CreatePairingResponse, Machine, randomPairingCode } from "@dididesk/protocol";
import * as v from "valibot";
import { PUBLIC_ORIGIN } from "./server-process.ts";

export async function pairMachine(url: string) {
  let cookie = "";
  async function call(
    base: string,
    path: string,
    body?: unknown,
    bearer?: string,
  ): Promise<unknown> {
    const response = await fetch(`${base}${path}`, {
      method: body === undefined ? "GET" : "POST",
      headers: {
        origin: PUBLIC_ORIGIN,
        cookie,
        "content-type": "application/json",
        ...(bearer !== undefined && { authorization: `Bearer ${bearer}` }),
      },
      ...(body !== undefined && { body: JSON.stringify(body) }),
    });
    if (!response.ok) throw new Error(`${path} answered ${response.status}`);
    const session = response.headers.getSetCookie().map((line) => line.split(";")[0]);
    if (session.length > 0) cookie = session.join("; ");
    return response.json();
  }

  await call(url, "/api/auth/sign-up/email", {
    name: "Ada",
    email: "ada@example.com",
    password: "correct horse battery staple",
  });
  const issuer = await generateSigningKey();
  const proof = await signKeyProof(issuer, PUBLIC_ORIGIN);
  await call(url, "/api/devices", { proof, label: "Laptop" });

  const host = await generateSigningKey();
  const code = randomPairingCode();
  const identity = {
    machineId: randomId(),
    hostKey: host.publicKey,
    name: "Studio Mac",
    platform: "macos" as const,
  };
  const hostToken = () => signHostToken(host, { aud: PUBLIC_ORIGIN, mid: identity.machineId });
  const registration = {
    ...identity,
    lookup: code.lookup,
    hostProof: await proveHost(code, identity),
  };
  const pairing = v.parse(
    CreatePairingResponse,
    await call(url, "/api/pairings", registration, await hostToken()),
  );
  const claim = { issuerKey: issuer.publicKey, issuerKind: "device" as const };
  const claimProof = await proveClaim(code, { ...identity, ...claim });
  await call(url, `/api/pairings/${pairing.pairingId}/claim`, { ...claim, claimProof });

  return {
    machineId: identity.machineId,
    hostToken,
    grant: async () => {
      const viewer = await generateSigningKey();
      const claims = { sub: "viewer-1", aud: identity.machineId, vk: viewer.publicKey };
      return signGrant(issuer, { ...claims, perm: ["view", "control"] });
    },
    machines: async (base: string) => v.parse(v.array(Machine), await call(base, "/api/machines")),
  };
}
