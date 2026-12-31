import {
  connect,
  type OpenDeskError,
  type Session,
  type SessionState,
  type SoundState,
} from "@opendesk/client";
import { type Device, openDevice, type Permission } from "@opendesk/client/device";
import { prepareHostSignIn, type PairedMachine } from "@opendesk/client/pairing";

export type ViewerLog = { states: SessionState[]; errors: string[] };

export type Viewer = {
  open(userId: string): Promise<string>;
  prove(): Promise<string>;
  claim(fragment: string): Promise<PairedMachine>;
  connect(options: ViewerConnection): void;
  setMuted(muted: boolean): void;
  sound(): SoundState | null;
  close(): void;
  log(): ViewerLog;
};

export type ViewerConnection = {
  machineId: string;
  hostKey: string;
  permissions?: Permission[];
};

declare global {
  interface Window {
    opendeskViewer: Viewer;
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

window.opendeskViewer = {
  async open(userId) {
    device = await openDevice(userId);
    return device.publicKey;
  },
  prove: () => current().proveKey(location.origin),
  async claim(fragment) {
    const pending = await prepareHostSignIn({
      serverUrl: location.origin,
      fragment,
      userId: current().userId,
    });
    return pending.approve(current().publicKey);
  },
  connect({ machineId, hostKey, permissions }) {
    const viewer = current();
    seen.states.length = 0;
    seen.errors.length = 0;
    session = connect({
      serverUrl: location.origin,
      machineId,
      hostKey,
      getGrant: ({ viewerKey }) => viewer.signGrant({ machineId, viewerKey, permissions }),
      video: element("video", "video"),
      input: element("surface", "div"),
    });
    session.on("state", (state) => seen.states.push(state));
    session.on("error", (error: OpenDeskError) => {
      seen.errors.push(error.code);
      console.warn(`${error.code}: ${error.message}`, error.cause);
    });
  },
  setMuted: (muted) => session?.setMuted(muted),
  sound: () => session?.sound ?? null,
  close: () => session?.close(),
  log: () => seen,
};
