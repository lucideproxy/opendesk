import { proveClaim, verifyHostProof } from "@opendesk/grants";
import {
  type ClaimPairingRequest,
  ClaimPairingResponse,
  type IssuerKind,
  LookupPairingResponse,
  Machine,
  type PairingCode,
  parseHostLogin,
  parsePairingCode,
  type Platform,
} from "@opendesk/protocol";
import { array } from "valibot";
import type { Fetch } from "../account/api.ts";
import { OpenDeskError } from "../errors.ts";
import { requestJson, type Server } from "./request-json.ts";

const PROJECT_AUTHORIZATION = /^Bearer [\w-]+\.[\w-]+\.[\w-]+$/;

export type Issuer = { key: string; kind: IssuerKind };

export type ClaimPairingOptions = {
  serverUrl: string | URL;
  code: string;
  issuer: Issuer;
  userId?: string | undefined;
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
  if (!code) throw new OpenDeskError("invalid-code", "The pairing code is not complete");
  const pending = await preview({ serverUrl, authorization }, code, options.userId);
  return pending.claim(issuer);
}

export type HostSignIn = {
  machine: Readonly<PairedMachine>;
  approve(deviceKey: string): Promise<PairedMachine>;
};

export async function prepareHostSignIn(options: {
  serverUrl: string | URL;
  fragment: string;
  userId: string;
  fetch?: Fetch | undefined;
  signal?: AbortSignal | undefined;
}): Promise<HostSignIn> {
  const { serverUrl, fragment, userId } = options;
  if (!userId) throw new OpenDeskError("invalid-options", "A signed-in user is required");
  const code = parseHostLogin(fragment);
  if (!code) throw new OpenDeskError("invalid-code", "The host sign-in link is invalid");
  const pending = await preview(
    { serverUrl, authorization: undefined, fetch: options.fetch, signal: options.signal },
    code,
    userId,
  );
  return {
    machine: pending.machine,
    approve: (key) => pending.claim({ kind: "device", key }),
  };
}

export type ProjectIssuer = Issuer & { kind: "project" };

export type ProjectPairing = {
  readonly machine: Readonly<PairedMachine>;
  claim(issuer: ProjectIssuer, signal?: AbortSignal): Promise<PairedMachine>;
};

export async function prepareProjectPairing(
  serverUrl: string | URL,
  authorization: string,
  input: string,
  signal?: AbortSignal,
): Promise<ProjectPairing> {
  if (!PROJECT_AUTHORIZATION.test(authorization)) {
    throw new OpenDeskError("invalid-options", "authorization must be a Bearer project token");
  }
  const code = parsePairingCode(input);
  if (!code) throw new OpenDeskError("invalid-code", "Enter the complete pairing code");
  const server = { serverUrl: String(serverUrl), authorization };
  const pending = await preview({ ...server, signal }, code);
  return {
    machine: pending.machine,
    claim: async (issuer: Issuer, claimSignal?: AbortSignal) => {
      if (issuer.kind !== "project") {
        throw new OpenDeskError("invalid-options", "Claim this computer with a project key");
      }
      return pending.claim(issuer, { ...server, signal: claimSignal });
    },
  };
}

async function preview(server: Server, code: PairingCode, expectedUserId?: string) {
  const { pairingId, hostProof, userId, ...machine } = await requestJson(server, {
    path: "api/pairings/lookup",
    body: { lookup: code.lookup, expectedUserId },
    schema: LookupPairingResponse,
  });
  if (expectedUserId !== undefined && userId === undefined) {
    throw new OpenDeskError(
      "server-outdated",
      "Update the server to add computers with an account",
    );
  }
  if (expectedUserId !== undefined && userId !== expectedUserId) {
    throw new OpenDeskError("unauthorized", "The server could not confirm the signed-in account");
  }
  if (!(await verifyHostProof(code, machine, hostProof))) {
    throw new OpenDeskError(
      "proof-failed",
      "The code is wrong, or the server changed the host's identity",
    );
  }
  Object.freeze(machine);
  return {
    machine,
    claim: (issuer: Issuer, caller: Server = server) =>
      claim(caller, code, pairingId, machine, issuer, expectedUserId),
  };
}

async function claim(
  server: Server,
  code: PairingCode,
  pairingId: string,
  machine: PairedMachine,
  issuer: Issuer,
  expectedUserId?: string,
): Promise<PairedMachine> {
  const { machineId, hostKey } = machine;
  const identity = { machineId, hostKey, issuerKey: issuer.key, issuerKind: issuer.kind };
  const body: ClaimPairingRequest = {
    issuerKey: issuer.key,
    issuerKind: issuer.kind,
    claimProof: await proveClaim(code, identity),
  };
  const claimedId = await requestJson(server, {
    path: `api/pairings/${pairingId}/claim`,
    body: expectedUserId === undefined ? body : { expectedUserId, claim: body },
    schema: ClaimPairingResponse,
  }).then(
    (claimed) => claimed.machineId,
    async (error: unknown) => {
      if (isAnswerLost(error) && (await isListed(server, machine))) return machineId;
      throw error;
    },
  );
  if (claimedId !== machineId) {
    throw new OpenDeskError("server-error", "The server claimed a different machine");
  }
  return machine;
}

function isAnswerLost(error: unknown): boolean {
  return (
    error instanceof OpenDeskError &&
    (error.code === "server-unreachable" || error.code === "server-error")
  );
}

async function isListed(server: Server, { machineId, hostKey }: PairedMachine): Promise<boolean> {
  const listed = await requestJson(server, { path: "api/machines", schema: array(Machine) }).catch(
    () => [],
  );
  return listed.some((machine) => machine.id === machineId && machine.hostKey === hostKey);
}
