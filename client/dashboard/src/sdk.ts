import { OpenDeskError } from "@opendesk/client";
import { type Device, openDevice } from "@opendesk/client/device";
import { claimPairing, type PairedMachine } from "@opendesk/client/pairing";
import { verifyHostProof } from "@opendesk/grants";
import { type LookupPairingResponse, type Machine, parsePairingCode } from "@opendesk/protocol";
import type { GetGrant } from "@opendesk/react";
import { registerDevice } from "./api/devices.ts";
import { request, RequestError } from "./api/http.ts";
import { confirmSession } from "./api/session-check.ts";
import { browserLabel } from "./lib/browser-label.ts";
import { UserFacingError } from "./lib/errors.ts";
import { type ErrorMessages, withReadableErrors } from "./sdk-errors.ts";

export { fingerprint as keyFingerprint } from "@opendesk/grants";
export type { PairedMachine };

export type Login = { sessionId: string; userId: string };

export type Pairing = { machine: PairedMachine; fingerprint: string };

export type ViewerCredentials = { hostKey: string; getGrant: GetGrant };

const WRONG_CODE =
  "That code is wrong. Compare it with the one OpenDesk shows, character by character.";
const NO_SUCH_CODE =
  "No computer is waiting with this code. Check for typos. Codes work once and expire after 5 minutes, so you may need a new one. If the computer shows that someone has access and it wasn't you, remove it in the OpenDesk settings there first.";

const PAIRING_MESSAGES: ErrorMessages = {
  "invalid-code": "The pairing code is 20 characters.",
  "proof-failed": WRONG_CODE,
  "pairing-not-found": NO_SUCH_CODE,
  "pairing-expired": "This code has expired. Get a new one on the computer and enter that.",
  "pairing-claimed":
    "Someone else already used this code, so they may have access to that computer. Open the OpenDesk settings there, remove that access, then pair again.",
  unauthorized: "Your session ended. Sign in again, then enter the code.",
};

const registrations = new Map<string, Promise<Device>>();

async function register(userId: string): Promise<Device> {
  const device = await withReadableErrors(() => openDevice(userId), {});
  const proof = await device.proveKey(window.location.origin);
  await registerDevice(proof, browserLabel(navigator.userAgent, navigator.maxTouchPoints));
  return device;
}

export function registerBrowser({ sessionId, userId }: Login): Promise<Device> {
  let registration = registrations.get(sessionId);
  if (!registration) {
    registration = register(userId);
    registrations.set(sessionId, registration);
    registration.catch(() => registrations.delete(sessionId));
  }
  return registration;
}

export async function previewPairing(input: string): Promise<PairedMachine> {
  const code = parsePairingCode(input);
  if (!code) throw new UserFacingError("The pairing code is 20 characters.");
  let found: LookupPairingResponse;
  try {
    found = await request("POST", "/api/pairings/lookup", { lookup: code.lookup });
  } catch (cause) {
    if (cause instanceof RequestError && cause.code === "not-found") {
      throw new UserFacingError(NO_SUCH_CODE);
    }
    throw cause;
  }
  const { machineId, hostKey, name, platform, hostProof } = found;
  const machine = { machineId, hostKey, name, platform };
  if (!(await verifyHostProof(code, machine, hostProof))) throw new UserFacingError(WRONG_CODE);
  return machine;
}

async function claim(device: Device, code: string): Promise<PairedMachine> {
  try {
    return await claimPairing({
      serverUrl: window.location.origin,
      code,
      issuer: { key: device.publicKey, kind: "device" },
    });
  } catch (cause) {
    if (cause instanceof OpenDeskError && cause.code === "unauthorized") await confirmSession();
    throw cause;
  }
}

export async function pairMachine(login: Login, code: string): Promise<Pairing> {
  const device = await registerBrowser(login);
  const machine = await withReadableErrors(() => claim(device, code), PAIRING_MESSAGES);
  return { machine, fingerprint: device.fingerprint };
}

export async function viewerCredentials(
  login: Login,
  { id: machineId, hostKey }: Machine,
): Promise<ViewerCredentials> {
  const device = await registerBrowser(login);
  return {
    hostKey,
    getGrant: ({ viewerKey }) => device.signGrant({ machineId, viewerKey }),
  };
}
