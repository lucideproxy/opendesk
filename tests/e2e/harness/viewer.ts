import { connect, type DidideskError, type Session, type SessionState } from "@dididesk/client";
import { type Device, enrollDevice, openDevice, type Permission } from "@dididesk/client/device";
import { claimPairing, type PairedMachine } from "@dididesk/client/pairing";

export type ViewerLog = { states: SessionState[]; errors: string[] };

export type Viewer = {
  open(userId: string): Promise<string>;
  prove(): Promise<string>;
  claim(code: string): Promise<PairedMachine>;
  enroll(machineId: string, recoveryCode: string): Promise<void>;
  connect(options: ViewerConnection): Promise<void>;
  close(): void;
  log(): ViewerLog;
};

export type ViewerConnection = {
  machineId: string;
  hostKey: string | null;
  permissions?: Permission[];
};

declare global {
  interface Window {
    didideskViewer: Viewer;
  }
}

let device: Device | null = null;
let session: Session | null = null;
const seen: ViewerLog = { states: [], errors: [] };

function current(): Device {
  if (!device) throw new Error("open a device first");
  return device;
}

function element<Name extends keyof HTMLElementTagNameMap>(
  id: string,
  name: Name,
): HTMLElementTagNameMap[Name] {
  const found = document.getElementById(id);
  if (found?.localName !== name) throw new Error(`the page has no ${name} with id ${id}`);
  return found as HTMLElementTagNameMap[Name];
}

window.didideskViewer = {
  async open(userId) {
    device = await openDevice(userId);
    return device.publicKey;
  },
  prove: () => current().proveKey(location.origin),
  async claim(code) {
    const issuer = { key: current().publicKey, kind: "device" as const };
    const machine = await claimPairing({ serverUrl: location.origin, code, issuer });
    await current().pinHostKey(machine.machineId, machine.hostKey);
    return machine;
  },
  async enroll(machineId, recoveryCode) {
    await enrollDevice({
      device: current(),
      serverUrl: location.origin,
      machineId,
      recoveryCode,
      label: "End to end browser",
    });
  },
  async connect({ machineId, hostKey, permissions }) {
    const viewer = current();
    const pinned = hostKey ?? (await viewer.hostKey(machineId));
    if (!pinned) throw new Error("no host key is pinned for this machine");
    seen.states.length = 0;
    seen.errors.length = 0;
    session = connect({
      serverUrl: location.origin,
      machineId,
      hostKey: pinned,
      getGrant: ({ viewerKey }) => viewer.signGrant({ machineId, viewerKey, permissions }),
      video: element("video", "video"),
      input: element("surface", "div"),
    });
    session.on("state", (state) => seen.states.push(state));
    session.on("error", (error: DidideskError) => {
      seen.errors.push(error.code);
      console.warn(`${error.code}: ${error.message}`, error.cause);
    });
  },
  close: () => session?.close(),
  log: () => seen,
};
