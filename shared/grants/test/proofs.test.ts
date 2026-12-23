import { expect, test } from "bun:test";
import { decodeRecoveryCode, parsePairingCode } from "@dididesk/protocol";
import type {
  buildDescriptionFixtures,
  buildPairingFixtures,
  buildRecoveryFixtures,
} from "../scripts/fixtures/proofs.ts";
import { readFixture } from "../scripts/generate-fixtures.ts";
import {
  deriveRecoveryKeys,
  toBase64Url,
  verifyClaimProof,
  verifyDescription,
  verifyEnrolled,
  verifyHostProof,
} from "../src/index.ts";

type Fixture<Build extends () => unknown> = Awaited<ReturnType<Build>>;

const pairing = JSON.parse(await readFixture("pairing.json")) as Fixture<
  typeof buildPairingFixtures
>;
const recovery = JSON.parse(await readFixture("recovery.json")) as Fixture<
  typeof buildRecoveryFixtures
>;
const descriptions = JSON.parse(await readFixture("descriptions.json")) as Fixture<
  typeof buildDescriptionFixtures
>;

test("typed pairing codes verify both proofs", async () => {
  for (const typed of [pairing.printed, ...pairing.typed]) {
    const code = parsePairingCode(typed);
    expect(code).toEqual(pairing.code);
    if (!code) throw new Error("unreachable");
    expect(await verifyHostProof(code, pairing.host, pairing.hostProof)).toBe(true);
    expect(await verifyClaimProof(code, pairing.claim, pairing.claimProof)).toBe(true);
  }
});

test("a swapped host key fails the pairing proof", async () => {
  const host = { ...pairing.host, hostKey: pairing.claim.issuerKey };
  expect(await verifyHostProof(pairing.code, host, pairing.hostProof)).toBe(false);
});

test("a wrong secret fails the pairing proof", async () => {
  const code = { ...pairing.code, secret: "0123456789FGHJM" };
  expect(await verifyHostProof(code, pairing.host, pairing.hostProof)).toBe(false);
});

test("a recovery code derives the same keys", async () => {
  const secret = decodeRecoveryCode(recovery.code);
  if (!secret) throw new Error("recovery code did not decode");
  const keys = await deriveRecoveryKeys(secret, recovery.machineId);
  expect(keys.signingKey.publicKey).toBe(recovery.publicKey);
  expect(toBase64Url(keys.macKey)).toBe(recovery.macKey);
  expect(await verifyEnrolled(keys.macKey, recovery.enrolled, recovery.enrolledProof)).toBe(true);
});

for (const item of descriptions) {
  test(`description: ${item.name}`, async () => {
    expect(await verifyDescription(item.publicKey, item.description, item.signature)).toBe(
      item.valid,
    );
  });
}
