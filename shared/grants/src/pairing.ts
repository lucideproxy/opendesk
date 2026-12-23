import type { IssuerKind, PairingCode, Platform } from "@dididesk/protocol";
import { utf8 } from "./encoding.ts";
import { deriveKey, mac, verifyMac } from "./mac.ts";

export type HostIdentity = {
  machineId: string;
  hostKey: string;
  name: string;
  platform: Platform;
};
export type PairingClaim = {
  machineId: string;
  hostKey: string;
  issuerKey: string;
  issuerKind: IssuerKind;
};

function pairKey(code: PairingCode): Promise<Uint8Array<ArrayBuffer>> {
  return deriveKey(utf8(code.secret), "dididesk.pair.v1", code.lookup);
}

function hostParts(host: HostIdentity): string[] {
  return ["host", host.machineId, host.hostKey, host.name, host.platform];
}

function claimParts(claim: PairingClaim): string[] {
  return ["claim", claim.machineId, claim.hostKey, claim.issuerKey, claim.issuerKind];
}

export async function proveHost(code: PairingCode, host: HostIdentity): Promise<string> {
  return mac(await pairKey(code), hostParts(host));
}

export async function verifyHostProof(
  code: PairingCode,
  host: HostIdentity,
  proof: string,
): Promise<boolean> {
  return verifyMac(await pairKey(code), hostParts(host), proof);
}

export async function proveClaim(code: PairingCode, claim: PairingClaim): Promise<string> {
  return mac(await pairKey(code), claimParts(claim));
}

export async function verifyClaimProof(
  code: PairingCode,
  claim: PairingClaim,
  proof: string,
): Promise<boolean> {
  return verifyMac(await pairKey(code), claimParts(claim), proof);
}
