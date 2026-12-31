import { mock } from "bun:test";
import * as sdk from "@opendesk/client";

type Listener = (value: never) => void;

export class FakeSession implements sdk.Session {
  state: sdk.SessionState = { status: "connecting", route: null };
  closed = false;
  keyboard: sdk.KeyboardState = { open: false, modifiers: [] };
  sound: sdk.SoundState = { available: false, muted: true };
  readonly pressedKeys: string[] = [];
  readonly settingsUpdates: unknown[] = [];
  gamepad: sdk.GamepadMode | null = null;
  private readonly listeners = new Map<string, Set<Listener>>();

  constructor(readonly options: sdk.ConnectOptions) {}

  on: sdk.Session["on"] = (name, listener) => {
    const registered = this.listeners.get(name) ?? new Set<Listener>();
    this.listeners.set(name, registered);
    registered.add(listener);
    return () => {
      registered.delete(listener);
    };
  };

  get listenerCount(): number {
    return [...this.listeners.values()].reduce((total, set) => total + set.size, 0);
  }

  emit(name: string, value: unknown): void {
    if (name === "state") this.state = value as sdk.SessionState;
    if (name === "sound") this.sound = value as sdk.SoundState;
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

  toggleModifier(modifier: sdk.ModifierKey): void {
    const { open, modifiers } = this.keyboard;
    const others = modifiers.filter((held) => held !== modifier);
    this.showKeyboard({
      open,
      modifiers: others.length < modifiers.length ? others : [...others, modifier],
    });
  }

  setGamepad(mode: sdk.GamepadMode | null): void {
    this.gamepad = mode;
  }

  readDataUsage(): Promise<sdk.DataUsage | null> {
    return Promise.resolve(null);
  }

  close(): void {
    this.closed = true;
  }

  private showKeyboard(keyboard: sdk.KeyboardState): void {
    this.keyboard = keyboard;
    this.emit("keyboard", keyboard);
  }
}

export const sessions: FakeSession[] = [];
export const connectFailure: { error: Error | null } = { error: null };

void mock.module("@opendesk/client", () => ({
  ...sdk,
  connect: (options: sdk.ConnectOptions) => {
    if (connectFailure.error) throw connectFailure.error;
    const session = new FakeSession(options);
    sessions.push(session);
    return session;
  },
}));

export function openSessions(): FakeSession[] {
  return sessions.filter((session) => !session.closed);
}

export function onlySession(): FakeSession {
  const [session, ...others] = openSessions();
  if (!session || others.length > 0) {
    throw new Error(`expected one open session, found ${openSessions().length}`);
  }
  return session;
}
