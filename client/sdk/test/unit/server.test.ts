import { expect, test } from "bun:test";
import { verifyGrant, verifyKeyProof, verifyProjectToken } from "@dididesk/grants";
import {
  fingerprint,
  fromBase64Url,
  signGrant,
  signingKeyFromSeed,
  signKeyProof,
  signProjectToken,
} from "../../src/server/index.ts";
import { fingerprints, identities } from "./support/fixtures.ts";

const ORIGIN = "https://desk.example.com";
const MACHINE_ID = "machine_0123456789AB";

test("signs everything a backend needs with a stored seed", async () => {
  const { seed, publicKey } = identities.project;
  const key = await signingKeyFromSeed(fromBase64Url(seed));
  expect(key.publicKey).toBe(publicKey);
  expect(await verifyKeyProof(await signKeyProof(key, ORIGIN), ORIGIN)).toBe(publicKey);
  const token = await signProjectToken(key, { aud: ORIGIN, sub: "customer-7" });
  expect(await verifyProjectToken(token, publicKey, ORIGIN)).toMatchObject({ sub: "customer-7" });
  const viewerKey = identities.viewer.publicKey;
  const grant = await signGrant(key, {
    sub: "customer-7",
    aud: MACHINE_ID,
    vk: viewerKey,
    perm: ["view"],
  });
  expect(await verifyGrant(grant, publicKey, MACHINE_ID)).toMatchObject({ vk: viewerKey });
  const shared = fingerprints.find((entry) => entry.publicKey === publicKey);
  expect(await fingerprint(publicKey)).toBe(shared?.fingerprint ?? "");
});
