import { type Device, enrollDevice, openDevice } from "@dididesk/client/device";
import { claimPairing, type PairedMachine } from "@dididesk/client/pairing";
import { verifyHostProof } from "@dididesk/grants";
import { type LookupPairingResponse, type Machine, parsePairingCode } from "@dididesk/protocol";
import type { GetGrant } from "@dididesk/react";
import { listDevices, registerDevice } from "./api/devices.ts";
import { request, RequestError } from "./api/http.ts";
import { browserLabel } from "./lib/browser-label.ts";
import { UserFacingError } from "./lib/errors.ts";
import { type ErrorMessages, withReadableErrors } from "./sdk-errors.ts";

export { fingerprint as keyFingerprint } from "@dididesk/grants";
export type { PairedMachine };

export type Pairing = { machine: PairedMachine; fingerprint: string };

export type ViewerCredentials = { hostKey: string; getGrant: GetGrant };

const WRONG_CODE =
  "That code is wrong. Compare it with the one on the Mac, character by character.";
const NO_SUCH_CODE =
  "No Mac is waiting with this code. Check for typos. Codes work once and expire after 5 minutes, so you may need a new one. If the Mac shows that someone has access and it wasn't you, remove it in the Dididesk settings there first.";

const PAIRING_MESSAGES: ErrorMessages = {
  "invalid-code": "The pairing code is 20 characters.",
  "proof-failed": WRONG_CODE,
  "pairing-not-found": NO_SUCH_CODE,
  "pairing-expired": "This code has expired. Get a new one on the Mac and enter that.",
  "pairing-claimed":
    "Someone else already used this code, so they may have access to that Mac. Open the Dididesk settings on the Mac, remove that access, then pair again.",
  unauthorized: "Your session ended. Sign in again, then enter the code.",
};

const devices = new Map<string, Promise<Device>>();

function deviceFor(userId: string): Promise<Device> {
  let device = devices.get(userId);
  if (!device) {
    device = withReadableErrors(() => openDevice(userId), {});
    devices.set(userId, device);
    device.catch(() => devices.delete(userId));
  }
  return device;
}

async function registerThisBrowser(device: Device): Promise<string> {
  const label = browserLabel(navigator.userAgent);
  await registerDevice(await device.proveKey(window.location.origin), label);
  return label;
}

export async function loadDeviceKey(userId: string): Promise<string> {
  return (await deviceFor(userId)).publicKey;
}

export async function loadAuthorizedMachines(
  userId: string,
  machines: Machine[],
): Promise<Set<string>> {
  const [device, registered] = await Promise.all([deviceFor(userId), listDevices()]);
  if (!registered.some((entry) => entry.key === device.publicKey)) return new Set();
  const pinned = await Promise.all(machines.map((machine) => device.hostKey(machine.id)));
  return new Set(
    machines.filter((machine, index) => pinned[index] === machine.hostKey).map(({ id }) => id),
  );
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

export async function pairMachine(userId: string, code: string): Promise<Pairing> {
  const device = await deviceFor(userId);
  await registerThisBrowser(device);
  return withReadableErrors(async () => {
    const machine = await claimPairing({
      serverUrl: window.location.origin,
      code,
      issuer: { key: device.publicKey, kind: "device" },
    });
    await device.pinHostKey(machine.machineId, machine.hostKey);
    return { machine, fingerprint: device.fingerprint };
  }, PAIRING_MESSAGES);
}

export async function authorizeBrowser(
  userId: string,
  machine: Machine,
  recoveryCode: string,
): Promise<string> {
  const device = await deviceFor(userId);
  const label = await registerThisBrowser(device);
  await withReadableErrors(
    () =>
      enrollDevice({
        device,
        serverUrl: window.location.origin,
        machineId: machine.id,
        recoveryCode,
        label,
      }),
    {
      "invalid-code": "The recovery code is 26 characters.",
      unauthorized: `That recovery code doesn't match ${machine.name}. Check it and try again.`,
      "host-offline": `${machine.name} is offline. It has to be on to accept the recovery code.`,
      timeout: `${machine.name} didn't answer. Check that it's awake, then try again.`,
      tampered:
        "The answer didn't prove it came from your Mac, so nothing was saved. Try again on a network you trust.",
      busy: `${machine.name} is busy with another connection. Disconnect it, then try again.`,
    },
  );
  return device.fingerprint;
}

export async function viewerCredentials(
  userId: string,
  machineId: string,
): Promise<ViewerCredentials | null> {
  const device = await deviceFor(userId);
  const hostKey = await device.hostKey(machineId);
  if (!hostKey) return null;
  return {
    hostKey,
    getGrant: ({ viewerKey }) => device.signGrant({ machineId, viewerKey }),
  };
}

export async function forgetMachine(userId: string, machineId: string): Promise<void> {
  await (await deviceFor(userId)).unpinHostKey(machineId);
}
