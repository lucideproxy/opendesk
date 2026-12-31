import { randomId, readIssuer, verifyGrant, verifyHostToken } from "@opendesk/grants";
import { type FormFactor, Id, type SignedInBrowser } from "@opendesk/protocol";
import * as v from "valibot";
import type { Database } from "../database/database.ts";
import { ApiFailure } from "../http/failure.ts";
import { findSignedInBrowser } from "../store/devices.ts";
import { findMachine, type MachineRecord } from "../store/machines.ts";
import { findProjectOwner } from "../store/projects.ts";
import type { Clock } from "../support/clock.ts";
import { sha256 } from "../support/secrets.ts";
import type { HostPeer, Peer, ViewerPeer } from "./peers.ts";

export type AdmissionRequest = {
  machineId: string;
  role: string | undefined;
  token: string | null;
  formFactor?: FormFactor | null;
};
export type Vouching = { browser: SignedInBrowser | null };
type TrustedUser = Vouching & { user: string; accountId: string };
type AdmissionServices = { database: Database; clock: Clock; publicOrigin: string };

export async function admit(
  services: AdmissionServices,
  { machineId, role, token, formFactor }: AdmissionRequest,
): Promise<Peer> {
  if (role !== "host" && role !== "viewer") {
    throw new ApiFailure("bad-request", "role must be host or viewer");
  }
  if (!token) throw new ApiFailure("unauthorized", "a signaling token is required");
  const machine = v.is(Id, machineId) ? await findMachine(services.database, machineId) : null;
  if (!machine) throw new ApiFailure("not-found", "no such machine");
  return role === "host"
    ? admitHost(services, machine, token, formFactor)
    : admitViewer(services, machine, token);
}

async function admitHost(
  { clock, publicOrigin }: AdmissionServices,
  machine: MachineRecord,
  token: string,
  formFactor: FormFactor | null | undefined,
): Promise<HostPeer> {
  const now = clock.now();
  const claims = await verifyHostToken(token, machine.hostKey, publicOrigin, { now });
  if (claims?.mid !== machine.id) throw new ApiFailure("unauthorized", "invalid host token");
  return {
    role: "host",
    id: randomId(),
    machineId: machine.id,
    ready: false,
    revokedBeforeReady: [],
    disconnectBeforeReady: false,
    ...(formFactor && { formFactor }),
    pingedAt: now.getTime(),
  };
}

async function admitViewer(
  { database, clock }: AdmissionServices,
  machine: MachineRecord,
  token: string,
): Promise<ViewerPeer> {
  const now = clock.now();
  const issuer = readIssuer(token);
  const claims = issuer ? await verifyGrant(token, issuer, machine.id, { now }) : null;
  if (!issuer || !claims) throw new ApiFailure("unauthorized", "invalid grant");
  const trusted = await findTrustedUser(database, machine, { issuer, subject: claims.sub, now });
  if (!trusted) throw new ApiFailure("forbidden", "this machine does not trust the grant's issuer");
  return {
    role: "viewer",
    id: randomId(),
    machineId: machine.id,
    ready: false,
    pingedAt: now.getTime(),
    issuer,
    userHash: await sha256(trusted.user),
    accountHash: await sha256(`user\n${trusted.accountId}`),
    sessions: [],
  };
}

export async function confirmGrant(
  { database, clock }: Pick<AdmissionServices, "database" | "clock">,
  { machineId, issuer, userHash }: ViewerPeer,
  grant: string,
): Promise<Vouching | null> {
  const now = clock.now();
  const claims = await verifyGrant(grant, issuer, machineId, { now });
  const machine = claims && (await findMachine(database, machineId));
  if (!machine) return null;
  const trusted = await findTrustedUser(database, machine, { issuer, subject: claims.sub, now });
  if (!trusted || (await sha256(trusted.user)) !== userHash) return null;
  return { browser: trusted.browser };
}

async function findTrustedUser(
  database: Database,
  { ownerId, projectKey, projectUser }: MachineRecord,
  { issuer, subject, now }: { issuer: string; subject: string; now: Date },
): Promise<TrustedUser | null> {
  if (projectKey !== null) {
    if (projectKey !== issuer || projectUser !== subject) return null;
    const accountId = await findProjectOwner(database, issuer);
    if (accountId === null) return null;
    return { user: `project\n${issuer}\n${subject}`, accountId, browser: null };
  }
  if (ownerId === null) return null;
  const browser = await findSignedInBrowser(database, { userId: ownerId, key: issuer }, now);
  return browser && { user: `user\n${ownerId}`, accountId: ownerId, browser };
}
