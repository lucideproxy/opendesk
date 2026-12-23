import { encodeRecoveryCode, groupCode, type PairingCode } from "@dididesk/protocol";
import {
  deriveRecoveryKeys,
  fingerprint,
  proveClaim,
  proveEnrolled,
  proveHost,
  type SignedDescription,
  signDescription,
  toBase64Url,
} from "../../src/index.ts";
import * as ids from "./identities.ts";

export async function buildPairingFixtures() {
  const code: PairingCode = { lookup: "ABCDE", secret: "0123456789FGHJK" };
  const host = {
    machineId: ids.MACHINE_ID,
    hostKey: ids.host.publicKey,
    name: "Büro Mac",
    platform: "macos" as const,
  };
  const claim = {
    machineId: ids.MACHINE_ID,
    hostKey: ids.host.publicKey,
    issuerKey: ids.device.publicKey,
    issuerKind: "device" as const,
  };
  return {
    code,
    printed: groupCode(code.lookup + code.secret),
    typed: ["abcde-o1234-56789-fghjk", " ABCDE 0i234 56789 FGHJK "],
    host,
    hostProof: await proveHost(code, host),
    claim,
    claimProof: await proveClaim(code, claim),
  };
}

export async function buildRecoveryFixtures() {
  const secret = Uint8Array.from({ length: 16 }, (_, index) => index * 17);
  const keys = await deriveRecoveryKeys(secret, ids.MACHINE_ID);
  const enrolled = {
    machineId: ids.MACHINE_ID,
    hostKey: ids.host.publicKey,
    deviceKey: ids.device.publicKey,
  };
  return {
    secret: toBase64Url(secret),
    code: groupCode(encodeRecoveryCode(secret)),
    machineId: ids.MACHINE_ID,
    publicKey: keys.signingKey.publicKey,
    macKey: toBase64Url(keys.macKey),
    enrolled,
    enrolledProof: await proveEnrolled(keys.macKey, enrolled),
  };
}

export async function buildDescriptionFixtures() {
  const description: SignedDescription = {
    kind: "offer",
    machineId: ids.MACHINE_ID,
    sessionId: ids.SESSION_ID,
    attempt: 1,
    challenge: ids.CHALLENGE,
    sdp: ids.SDP,
  };
  const signature = await signDescription(ids.host.key, description);
  const changes: Record<string, Partial<SignedDescription>> = {
    "changed fingerprint": { sdp: ids.SDP.replace("AA:BB", "AA:BC") },
    "other challenge": { challenge: ids.OTHER_CHALLENGE },
    "other attempt": { attempt: 2 },
    "other machine": { machineId: ids.OTHER_MACHINE_ID },
    "other kind": { kind: "answer" },
  };
  const publicKey = ids.host.publicKey;
  return [
    { name: "valid offer", publicKey, description, signature, valid: true },
    {
      name: "wrong signer",
      publicKey: ids.stranger.publicKey,
      description,
      signature,
      valid: false,
    },
    ...Object.entries(changes).map(([name, change]) => ({
      name,
      publicKey,
      description: { ...description, ...change },
      signature,
      valid: false,
    })),
  ];
}

export async function buildFingerprintFixtures() {
  return await Promise.all(
    [ids.host, ids.device, ids.project].map(async ({ publicKey }) => ({
      publicKey,
      fingerprint: await fingerprint(publicKey),
    })),
  );
}
