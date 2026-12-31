import {
  type RefCallback,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useKeyboardRelease } from "./keyboard-release.ts";
import {
  type ConnectOptions,
  connect,
  DEFAULT_SETTINGS,
  type GamepadMode,
  type GamepadReport,
  type GetGrant,
  type KeyboardState,
  type ModifierKey,
  type NoticeCode,
  OpenDeskError,
  type Route,
  type Session,
  type SessionState,
  type SessionStats,
  type SoundState,
  type StreamSettings,
} from "./sdk.ts";
import { useViewOnly } from "./use-view-only.ts";

export type UseRemoteDesktopOptions = {
  serverUrl: string | URL;
  machineId: string;
  hostKey: string;
  getGrant: GetGrant;
  viewOnly?: boolean | undefined;
  routes?: readonly Route[] | undefined;
  settings?: StreamSettings | undefined;
  gamepad?: GamepadMode | null | undefined;
  onStateChange?: ((state: SessionState) => void) | undefined;
  onStats?: ((stats: SessionStats) => void) | undefined;
  onNotice?: ((code: NoticeCode) => void) | undefined;
  onError?: ((error: OpenDeskError) => void) | undefined;
  onKeyboardChange?: ((keyboard: KeyboardState) => void) | undefined;
  onGamepadChange?: ((report: GamepadReport) => void) | undefined;
  onKeyboardRelease?: (() => void) | undefined;
  onSoundChange?: ((sound: SoundState) => void) | undefined;
};

export type RemoteDesktopControls = {
  focus: () => void;
  requestPointerLock: () => void;
  reconnect: () => void;
  setMuted: (muted: boolean) => void;
  openKeyboard: () => void;
  closeKeyboard: () => void;
  pressKey: (code: string) => void;
  toggleModifier: (modifier: ModifierKey) => void;
};

type Snapshot = {
  state: SessionState;
  keyboard: KeyboardState;
  sound: SoundState;
  stats: SessionStats | null;
  notice: NoticeCode | null;
  error: OpenDeskError | null;
};

export type RemoteDesktopSession = Snapshot & {
  videoRef: RefCallback<HTMLVideoElement>;
  inputRef: RefCallback<HTMLElement>;
  controls: RemoteDesktopControls;
};

const CLOSED_KEYBOARD: KeyboardState = { open: false, modifiers: [] };

const IDLE: Snapshot = {
  state: { status: "connecting", route: null },
  keyboard: CLOSED_KEYBOARD,
  sound: { available: false, muted: true },
  stats: null,
  notice: null,
  error: null,
};

function asOpenDeskError(cause: unknown): OpenDeskError {
  if (cause instanceof OpenDeskError) return cause;
  return new OpenDeskError("internal", "The session could not be started", { cause });
}

function closeReason(cause: unknown) {
  const isInsecure = cause instanceof OpenDeskError && cause.code === "insecure-context";
  return isInsecure ? "unsupported-browser" : "internal";
}

function chosenGamepad({ gamepad, viewOnly }: UseRemoteDesktopOptions): GamepadMode | null {
  return viewOnly ? null : (gamepad ?? null);
}

export function useRemoteDesktop(options: UseRemoteDesktopOptions): RemoteDesktopSession {
  const [video, setVideo] = useState<HTMLVideoElement | null>(null);
  const [input, setInput] = useState<HTMLElement | null>(null);
  const [snapshot, setSnapshot] = useState(IDLE);
  const [generation, setGeneration] = useState(0);
  const current = useRef<Session | null>(null);
  const latest = useRef(options);

  useLayoutEffect(() => {
    latest.current = options;
  });

  const viewOnly = options.viewOnly ?? false;
  useViewOnly(input, viewOnly);
  useKeyboardRelease(input, options.onKeyboardRelease);

  const serverUrl = String(options.serverUrl);
  const { machineId, hostKey } = options;
  const routes = options.routes?.join(",");
  const {
    maxWidth = DEFAULT_SETTINGS.maxWidth,
    maxHeight = DEFAULT_SETTINGS.maxHeight,
    maxFps = DEFAULT_SETTINGS.maxFps,
    maxKbps = DEFAULT_SETTINGS.maxKbps,
    keepSize = DEFAULT_SETTINGS.keepSize,
  } = options.settings ?? {};

  const change = useCallback((patch: Partial<Snapshot>) => {
    setSnapshot((previous) => ({ ...previous, ...patch }));
  }, []);

  const fail = useCallback(
    (cause: unknown) => {
      const error = asOpenDeskError(cause);
      change({ error });
      latest.current.onError?.(error);
    },
    [change],
  );

  useEffect(() => {
    if (!video) return;
    const publish = (state: SessionState) => {
      change(state.status === "connected" ? { state, error: null } : { state });
      latest.current.onStateChange?.(state);
    };
    const connectOptions: ConnectOptions = {
      serverUrl,
      machineId,
      hostKey,
      video,
      input,
      getGrant: (request) => latest.current.getGrant(request),
      routes: routes === undefined ? undefined : (routes.split(",").filter(Boolean) as Route[]),
      settings: latest.current.settings,
    };
    let session: Session;
    try {
      session = connect(connectOptions);
    } catch (cause) {
      let abandoned = false;
      queueMicrotask(() => {
        if (abandoned) return;
        publish({ status: "closed", reason: closeReason(cause) });
        fail(cause);
      });
      return () => {
        abandoned = true;
        setSnapshot(IDLE);
      };
    }
    current.current = session;
    latest.current.onStateChange?.(session.state);
    latest.current.onSoundChange?.(session.sound);
    const subscriptions = [
      session.on("state", publish),
      session.on("stats", (stats) => {
        change({ stats });
        latest.current.onStats?.(stats);
      }),
      session.on("notice", ({ code }) => {
        change({ notice: code });
        latest.current.onNotice?.(code);
      }),
      session.on("keyboard", (keyboard) => {
        change({ keyboard });
        latest.current.onKeyboardChange?.(keyboard);
      }),
      session.on("gamepad", (report) => latest.current.onGamepadChange?.(report)),
      session.on("sound", (sound) => {
        change({ sound });
        latest.current.onSoundChange?.(sound);
      }),
      session.on("error", fail),
    ];
    session.setGamepad(chosenGamepad(latest.current));
    return () => {
      for (const unsubscribe of subscriptions) unsubscribe();
      current.current = null;
      session.close();
      setSnapshot(IDLE);
    };
  }, [video, input, serverUrl, machineId, hostKey, routes, generation, change, fail]);

  useEffect(() => {
    try {
      current.current?.updateSettings({ maxWidth, maxHeight, maxFps, maxKbps, keepSize });
    } catch (cause) {
      queueMicrotask(() => fail(cause));
    }
  }, [maxWidth, maxHeight, maxFps, maxKbps, keepSize, fail]);

  useLayoutEffect(() => {
    if (viewOnly) current.current?.closeKeyboard();
  }, [viewOnly]);

  const gamepad = chosenGamepad(options);
  useLayoutEffect(() => {
    current.current?.setGamepad(gamepad);
  }, [gamepad]);

  const controls = useMemo((): RemoteDesktopControls => {
    const controlled = () => (latest.current.viewOnly ? null : current.current);
    return {
      focus: () => input?.focus({ preventScroll: true }),
      requestPointerLock: () => {
        if (!input || latest.current.viewOnly) return;
        input.focus({ preventScroll: true });
        Promise.resolve(input.requestPointerLock()).catch((cause: unknown) => {
          fail(new OpenDeskError("internal", "The browser did not lock the pointer", { cause }));
        });
      },
      reconnect: () => setGeneration((value) => value + 1),
      setMuted: (muted) => current.current?.setMuted(muted),
      openKeyboard: () => controlled()?.openKeyboard(),
      closeKeyboard: () => controlled()?.closeKeyboard(),
      pressKey: (code) => controlled()?.pressKey(code),
      toggleModifier: (modifier) => controlled()?.toggleModifier(modifier),
    };
  }, [input, fail]);

  return { videoRef: setVideo, inputRef: setInput, ...snapshot, controls };
}
