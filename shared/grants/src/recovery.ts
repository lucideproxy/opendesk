import { type SigningKey, signingKeyFromSeed } from "./keys.ts";
import { deriveKey, mac, verifyMac } from "./mac.ts";

const SALT = "dididesk.recovery.v1";

export type RecoveryKeys = { signingKey: SigningKey; macKey: Uint8Array<ArrayBuffer> };
export type EnrollmentProof = { machineId: string; hostKey: string; deviceKey: string };

export async function deriveRecoveryKeys(
  secret: Uint8Array<ArrayBuffer>,
  machineId: string,
): Promise<RecoveryKeys> {
  const seed = await deriveKey(secret, SALT, `sign\n${machineId}`);
  const macKey = await deriveKey(secret, SALT, `mac\n${machineId}`);
  return { signingKey: await signingKeyFromSeed(seed), macKey };
}

function enrolledParts(proof: EnrollmentProof): string[] {
  return ["enrolled", proof.machineId, proof.hostKey, proof.deviceKey];
}

export function proveEnrolled(
  macKey: Uint8Array<ArrayBuffer>,
  proof: EnrollmentProof,
): Promise<string> {
  return mac(macKey, enrolledParts(proof));
}

export function verifyEnrolled(
  macKey: Uint8Array<ArrayBuffer>,
  proof: EnrollmentProof,
  value: string,
): Promise<boolean> {
  return verifyMac(macKey, enrolledParts(proof), value);
}
