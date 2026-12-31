import { mock } from "bun:test";
import * as client from "@opendesk/client";
import * as deviceModule from "@opendesk/client/device";

export const DEVICE_KEY = "D".repeat(42) + "A";
export const DEVICE_FINGERPRINT = "ABCD-EFGH-JKMN";

let logins = 0;

export function newLogin(): { sessionId: string; userId: string } {
  logins += 1;
  return { sessionId: `session-${logins}`, userId: "user-1" };
}

const device: deviceModule.Device = {
  userId: "user-1",
  publicKey: DEVICE_KEY,
  fingerprint: DEVICE_FINGERPRINT,
  proveKey: (serverUrl) => Promise.resolve(`proof-for:${String(serverUrl)}`),
  signGrant: ({ machineId, viewerKey }) => Promise.resolve(`grant:${machineId}:${viewerKey}`),
};

type Listener = (value: never) => void;

export class FakeSession implements client.Session {
  state: client.SessionState = { status: "connecting", route: null };
  closed = false;
  keyboard: client.KeyboardState = { open: false, modifiers: [] };
  sound: client.SoundState = { available: false, muted: true };
  readonly pressedKeys: string[] = [];
  readonly settingsUpdates: unknown[] = [];
  gamepad: client.GamepadMode | null = null;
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
    if (name === "sound") this.sound = value as client.SoundState;
    for (const listener of this.listeners.get(name) ?? []) listener(value as never);
  }

  updateSettings(settings: unknown): void {
    this.settingsUpdates.push(settings);
  }

  setMuted(muted: boolean): void {
    this.emit("sound", { ...this.sound, muted });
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

  setGamepad(mode: client.GamepadMode | null): void {
    this.gamepad = mode;
  }

  readDataUsage(): Promise<client.DataUsage | null> {
    return Promise.resolve(null);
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
}

void mock.module("@opendesk/client", () => ({
  ...client,
  connect: (options: client.ConnectOptions) => {
    const session = new FakeSession(options);
    sessions.push(session);
    return session;
  },
}));

void mock.module("@opendesk/client/device", () => ({
  ...deviceModule,
  openDevice: () => Promise.resolve(device),
}));
