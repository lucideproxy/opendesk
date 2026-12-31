import type { GamepadMode } from "./gamepad/gamepad-capture.ts";
import type { ModifierKey } from "./input/screen-keyboard.ts";
import type { StreamSettings } from "./media/settings.ts";
import type { SoundState } from "./media/sound.ts";
import { checkOptions, type ConnectOptions } from "./session/options.ts";
import type { SessionState } from "./session/state.ts";
import { type SessionEvents, ViewerSession } from "./session/viewer-session.ts";
import type { DataUsage } from "./stats/data-meter.ts";
import { DEFAULT_TIMING } from "./timing.ts";

export interface Session {
  readonly state: SessionState;
  readonly sound: SoundState;
  on<Name extends keyof SessionEvents>(
    name: Name,
    listener: (value: SessionEvents[Name]) => void,
  ): () => void;
  updateSettings(settings: StreamSettings): void;
  setMuted(muted: boolean): void;
  openKeyboard(): void;
  closeKeyboard(): void;
  pressKey(code: string): void;
  toggleModifier(modifier: ModifierKey): void;
  setGamepad(mode: GamepadMode | null): void;
  readDataUsage(): Promise<DataUsage | null>;
  close(): void;
}

export function connect(options: ConnectOptions): Session {
  checkOptions(options);
  return new ViewerSession(options, DEFAULT_TIMING);
}
