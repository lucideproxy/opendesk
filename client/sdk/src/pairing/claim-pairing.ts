import { proveClaim, verifyHostProof } from "@dididesk/grants";
import {
  type ClaimPairingRequest,
  ClaimPairingResponse,
  type IssuerKind,
  LookupPairingResponse,
  parsePairingCode,
  type Platform,
} from "@dididesk/protocol";
import { DidideskError } from "../errors.ts";
import { postJson } from "./post-json.ts";

export type Issuer = { key: string; kind: IssuerKind };

export type ClaimPairingOptions = {
  serverUrl: string | URL;
  code: string;
  issuer: Issuer;
  authorization?: string | undefined;
};

export type PairedMachine = {
  machineId: string;
  hostKey: string;
  name: string;
  platform: Platform;
};

export async function claimPairing(options: ClaimPairingOptions): Promise<PairedMachine> {
  const { serverUrl, issuer, authorization } = options;
  const code = parsePairingCode(options.code);
  if (!code) throw new DidideskError("invalid-code", "The pairing code is not complete");
  const server = { serverUrl, authorization };
  const { pairingId, hostProof, ...machine } = await postJson(server, {
    path: "api/pairings/lookup",
    body: { lookup: code.lookup },
    schema: LookupPairingResponse,
  });
  if (!(await verifyHostProof(code, machine, hostProof))) {
    throw new DidideskError(
      "proof-failed",
      "The code is wrong, or the server changed the host's identity",
    );
  }
  const { machineId, hostKey } = machine;
  const claim = { machineId, hostKey, issuerKey: issuer.key, issuerKind: issuer.kind };
  const body: ClaimPairingRequest = {
    issuerKey: issuer.key,
    issuerKind: issuer.kind,
    claimProof: await proveClaim(code, claim),
  };
  const claimed = await postJson(server, {
    path: `api/pairings/${pairingId}/claim`,
    body,
    schema: ClaimPairingResponse,
  });
  if (claimed.machineId !== machineId) {
    throw new DidideskError("server-error", "The server claimed a different machine");
  }
  return machine;
}
