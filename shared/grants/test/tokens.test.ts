import { describe, expect, test } from "bun:test";
import { readFixture } from "../scripts/generate-fixtures.ts";
import {
  generateSigningKey,
  readIssuer,
  signGrant,
  verifyGrant,
  verifyHostToken,
  verifyKeyProof,
  verifyProjectToken,
  type VerifyTiming,
} from "../src/index.ts";

type Case = {
  name: string;
  kind: "grant" | "host" | "project" | "key";
  issuerKey: string;
  audience: string;
  token: string;
  valid: boolean;
};

const fixture = JSON.parse(await readFixture("tokens.json")) as { now: number; cases: Case[] };
const now = new Date(fixture.now * 1000);
const verifyKey = async (token: string, key: string, origin: string, timing?: VerifyTiming) =>
  (await verifyKeyProof(token, origin, timing)) === key ? key : null;
const verifiers = {
  grant: verifyGrant,
  host: verifyHostToken,
  project: verifyProjectToken,
  key: verifyKey,
};

describe("token fixtures", () => {
  for (const item of fixture.cases) {
    test(item.name, async () => {
      const claims = await verifiers[item.kind](item.token, item.issuerKey, item.audience, { now });
      expect(claims !== null).toBe(item.valid);
    });
  }
});

test("a freshly generated key signs a grant that names it as issuer", async () => {
  const [issuer, viewer] = await Promise.all([generateSigningKey(), generateSigningKey()]);
  const machineId = "machine_0123456789AB";
  const token = await signGrant(issuer, {
    sub: "user",
    aud: machineId,
    vk: viewer.publicKey,
    perm: ["view"],
  });
  expect(readIssuer(token)).toBe(issuer.publicKey);
  expect((await verifyGrant(token, issuer.publicKey, machineId))?.vk).toBe(viewer.publicKey);
});

test("lifetimes over the limit cannot be signed", async () => {
  const issuer = await generateSigningKey();
  const claims = {
    sub: "user",
    aud: "machine_0123456789AB",
    vk: issuer.publicKey,
    perm: ["view" as const],
  };
  expect(() => signGrant(issuer, claims, { ttlSeconds: 301 })).toThrow(RangeError);
});

test("readIssuer rejects garbage", () => {
  expect(readIssuer("")).toBeNull();
  expect(readIssuer("a.b.c")).toBeNull();
});
