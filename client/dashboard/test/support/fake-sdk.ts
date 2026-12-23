import { mock } from "bun:test";
import * as client from "@dididesk/client";
import * as deviceModule from "@dididesk/client/device";

export const DEVICE_KEY = "D".repeat(42) + "A";
export const DEVICE_FINGERPRINT = "ABCD-EFGH-JKMN";

export const pinned = new Map<string, string>();
export const enrollment: { error: Error | null; calls: deviceModule.EnrollOptions[] } = {
  error: null,
  calls: [],
};

const device: deviceModule.Device = {
  userId: "user-1",
  publicKey: DEVICE_KEY,
  fingerprint: DEVICE_FINGERPRINT,
  proveKey: (serverUrl) => Promise.resolve(`proof-for:${String(serverUrl)}`),
  signGrant: ({ machineId, viewerKey }) => Promise.resolve(`grant:${machineId}:${viewerKey}`),
  hostKey: (machineId) => Promise.resolve(pinned.get(machineId) ?? null),
  pinHostKey: (machineId, hostKey) => {
    pinned.set(machineId, hostKey);
    return Promise.resolve();
  },
  unpinHostKey: (machineId) => {
    pinned.delete(machineId);
    return Promise.resolve();
  },
};

type Listener = (value: never) => void;

export class FakeSession implements client.Session {
  state: client.SessionState = { status: "connecting", route: null };
  closed = false;
  keyboard: client.KeyboardState = { open: false, modifiers: [] };
  readonly pressedKeys: string[] = [];
  readonly settingsUpdates: unknown[] = [];
  private readonly listeners = new Map<string, Set<Listener>>();

  constructor(readonly options: client.ConnectOptions) {}

  on: client.Session["on"] = (name, listener) => {
    const registered = this.listeners.get(name) ?? new Set<Listener>();
    this.listeners.set(name, registered);
    registered.add(listener);
    return () => {
      registered.delete(listener);
    };
  };

  emit(name: string, value: unknown): void {
    if (name === "state") this.state = value as client.SessionState;
    for (const listener of this.listeners.get(name) ?? []) listener(value as never);
  }

  updateSettings(settings: unknown): void {
    this.settingsUpdates.push(settings);
  }

  openKeyboard(): void {
    this.showKeyboard({ open: true, modifiers: [] });
  }

  closeKeyboard(): void {
    this.showKeyboard({ open: false, modifiers: [] });
  }

  pressKey(code: string): void {
    this.pressedKeys.push(code);
  }

  toggleModifier(modifier: client.ModifierKey): void {
    const { open, modifiers } = this.keyboard;
    const others = modifiers.filter((held) => held !== modifier);
    this.showKeyboard({
      open,
      modifiers: others.length < modifiers.length ? others : [...others, modifier],
    });
  }

  close(): void {
    this.closed = true;
  }

  private showKeyboard(keyboard: client.KeyboardState): void {
    this.keyboard = keyboard;
    this.emit("keyboard", keyboard);
  }
}

export const sessions: FakeSession[] = [];

export function resetSdk(): void {
  sessions.length = 0;
  pinned.clear();
  enrollment.error = null;
  enrollment.calls.length = 0;
}

void mock.module("@dididesk/client", () => ({
  ...client,
  connect: (options: client.ConnectOptions) => {
    const session = new FakeSession(options);
    sessions.push(session);
    return session;
  },
}));

void mock.module("@dididesk/client/device", () => ({
  ...deviceModule,
  openDevice: () => Promise.resolve(device),
  enrollDevice: (options: deviceModule.EnrollOptions) => {
    enrollment.calls.push(options);
    return enrollment.error
      ? Promise.reject(enrollment.error)
      : Promise.resolve({ hostKey: "H".repeat(42) + "A" });
  },
}));
