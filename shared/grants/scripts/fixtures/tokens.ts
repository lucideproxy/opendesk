import { SignJWT } from "jose";
import {
  deriveRecoveryKeys,
  type SigningKey,
  signEnrollment,
  signGrant,
  signHostToken,
  signKeyProof,
  signProjectToken,
  type TokenTiming,
} from "../../src/index.ts";
import * as ids from "./identities.ts";

const timing: TokenTiming = { now: ids.NOW, id: ids.TOKEN_ID };

function shifted(seconds: number): TokenTiming {
  return { ...timing, now: new Date(ids.NOW.getTime() + seconds * 1000) };
}

function rawGrant(key: SigningKey, typ: string, lifetime: number, perm: string[]) {
  return new SignJWT({ v: 1, vk: ids.viewer.publicKey, perm })
    .setProtectedHeader({ alg: "EdDSA", typ })
    .setIssuer(key.publicKey)
    .setSubject("user-1")
    .setAudience(ids.MACHINE_ID)
    .setIssuedAt(ids.NOW_SECONDS)
    .setExpirationTime(ids.NOW_SECONDS + lifetime)
    .setJti(ids.TOKEN_ID)
    .sign(key.privateKey);
}

function tamper(token: string): string {
  const [header = "", payload = "", signature = ""] = token.split(".");
  const claims = JSON.parse(atob(payload.replace(/-/g, "+").replace(/_/g, "/"))) as object;
  const changed = btoa(JSON.stringify({ ...claims, sub: "user-2" }))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
  return [header, changed, signature].join(".");
}

export async function buildTokenFixtures() {
  const claims = {
    sub: "user-1",
    aud: ids.MACHINE_ID,
    vk: ids.viewer.publicKey,
    perm: ["view" as const, "control" as const],
  };
  const grant = await signGrant(ids.device.key, claims, timing);
  const recovery = await deriveRecoveryKeys(new Uint8Array(16).fill(9), ids.MACHINE_ID);
  const issuerKey = ids.device.publicKey;
  const audience = ids.MACHINE_ID;
  const grantCase = { kind: "grant", issuerKey, audience };
  const [header = "", payload = ""] = grant.split(".");
  const unsigned = btoa('{"alg":"none","typ":"dididesk-grant+jwt"}').replace(/=+$/, "");
  return {
    now: ids.NOW_SECONDS,
    identities: Object.fromEntries(
      Object.entries({
        host: ids.host,
        device: ids.device,
        viewer: ids.viewer,
        project: ids.project,
        stranger: ids.stranger,
      }).map(([name, { seed, publicKey }]) => [name, { seed, publicKey }]),
    ),
    cases: [
      { name: "device grant", ...grantCase, token: grant, valid: true },
      {
        name: "view only grant",
        ...grantCase,
        token: await signGrant(ids.device.key, { ...claims, perm: ["view"] }, timing),
        valid: true,
      },
      {
        name: "project grant",
        ...grantCase,
        issuerKey: ids.project.publicKey,
        token: await signGrant(ids.project.key, claims, timing),
        valid: true,
      },
      {
        name: "expired inside tolerance",
        ...grantCase,
        token: await signGrant(ids.device.key, claims, shifted(-150)),
        valid: true,
      },
      {
        name: "expired",
        ...grantCase,
        token: await signGrant(ids.device.key, claims, shifted(-600)),
        valid: false,
      },
      {
        name: "issued in the future",
        ...grantCase,
        token: await signGrant(ids.device.key, claims, shifted(600)),
        valid: false,
      },
      {
        name: "wrong machine",
        ...grantCase,
        audience: ids.OTHER_MACHINE_ID,
        token: grant,
        valid: false,
      },
      {
        name: "wrong issuer",
        ...grantCase,
        issuerKey: ids.stranger.publicKey,
        token: grant,
        valid: false,
      },
      { name: "changed subject", ...grantCase, token: tamper(grant), valid: false },
      { name: "unsigned", ...grantCase, token: `${unsigned}.${payload}.AA`, valid: false },
      { name: "missing signature", ...grantCase, token: `${header}.${payload}.`, valid: false },
      {
        name: "lifetime too long",
        ...grantCase,
        token: await rawGrant(ids.device.key, "dididesk-grant+jwt", 86_400, ["view"]),
        valid: false,
      },
      {
        name: "wrong type",
        ...grantCase,
        token: await rawGrant(ids.device.key, "dididesk-host+jwt", 120, ["view"]),
        valid: false,
      },
      {
        name: "control without view",
        ...grantCase,
        token: await rawGrant(ids.device.key, "dididesk-grant+jwt", 120, ["control"]),
        valid: false,
      },
      {
        name: "enrollment",
        kind: "enroll",
        issuerKey: recovery.signingKey.publicKey,
        audience,
        token: await signEnrollment(
          recovery.signingKey,
          { aud: ids.MACHINE_ID, dk: ids.device.publicKey, label: "Work laptop" },
          timing,
        ),
        valid: true,
      },
      {
        name: "host token",
        kind: "host",
        issuerKey: ids.host.publicKey,
        audience: ids.ORIGIN,
        token: await signHostToken(ids.host.key, { aud: ids.ORIGIN, mid: ids.MACHINE_ID }, timing),
        valid: true,
      },
      {
        name: "host token for another server",
        kind: "host",
        issuerKey: ids.host.publicKey,
        audience: "https://other.example.com",
        token: await signHostToken(ids.host.key, { aud: ids.ORIGIN, mid: ids.MACHINE_ID }, timing),
        valid: false,
      },
      {
        name: "project token",
        kind: "project",
        issuerKey: ids.project.publicKey,
        audience: ids.ORIGIN,
        token: await signProjectToken(
          ids.project.key,
          { aud: ids.ORIGIN, sub: "customer-7" },
          timing,
        ),
        valid: true,
      },
      {
        name: "key proof",
        kind: "key",
        issuerKey: ids.project.publicKey,
        audience: ids.ORIGIN,
        token: await signKeyProof(ids.project.key, ids.ORIGIN, timing),
        valid: true,
      },
      {
        name: "key proof for another server",
        kind: "key",
        issuerKey: ids.project.publicKey,
        audience: "https://other.example.com",
        token: await signKeyProof(ids.project.key, ids.ORIGIN, timing),
        valid: false,
      },
      {
        name: "project token as key proof",
        kind: "key",
        issuerKey: ids.project.publicKey,
        audience: ids.ORIGIN,
        token: await signProjectToken(
          ids.project.key,
          { aud: ids.ORIGIN, sub: "customer-7" },
          timing,
        ),
        valid: false,
      },
    ],
  };
}
