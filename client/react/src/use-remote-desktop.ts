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
  type GetGrant,
  type KeyboardState,
  type ModifierKey,
  type NoticeCode,
  DidideskError,
  type Route,
  type Session,
  type SessionState,
  type SessionStats,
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
  onStateChange?: ((state: SessionState) => void) | undefined;
  onStats?: ((stats: SessionStats) => void) | undefined;
  onNotice?: ((code: NoticeCode) => void) | undefined;
  onError?: ((error: DidideskError) => void) | undefined;
  onKeyboardChange?: ((keyboard: KeyboardState) => void) | undefined;
  onKeyboardRelease?: (() => void) | undefined;
};

export type RemoteDesktopControls = {
  focus: () => void;
  requestPointerLock: () => void;
  reconnect: () => void;
  openKeyboard: () => void;
  closeKeyboard: () => void;
  pressKey: (code: string) => void;
  toggleModifier: (modifier: ModifierKey) => void;
};

type Snapshot = {
  state: SessionState;
  keyboard: KeyboardState;
  stats: SessionStats | null;
  notice: NoticeCode | null;
  error: DidideskError | null;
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
  stats: null,
  notice: null,
  error: null,
};

function asDidideskError(cause: unknown): DidideskError {
  if (cause instanceof DidideskError) return cause;
  return new DidideskError("internal", "The session could not be started", { cause });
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
  const { maxWidth, maxHeight, maxFps, maxKbps } = options.settings ?? {};

  const change = useCallback((patch: Partial<Snapshot>) => {
    setSnapshot((previous) => ({ ...previous, ...patch }));
  }, []);

  const fail = useCallback(
    (cause: unknown) => {
      const error = asDidideskError(cause);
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
      settings: { ...latest.current.settings, maxWidth, maxHeight },
    };
    let session: Session;
    try {
      session = connect(connectOptions);
    } catch (cause) {
      let abandoned = false;
      queueMicrotask(() => {
        if (abandoned) return;
        publish({ status: "closed", reason: "internal" });
        fail(cause);
      });
      return () => {
        abandoned = true;
        setSnapshot(IDLE);
      };
    }
    current.current = session;
    latest.current.onStateChange?.(session.state);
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
      session.on("error", fail),
    ];
    return () => {
      for (const unsubscribe of subscriptions) unsubscribe();
      current.current = null;
      session.close();
      setSnapshot(IDLE);
    };
  }, [
    video,
    input,
    serverUrl,
    machineId,
    hostKey,
    routes,
    maxWidth,
    maxHeight,
    generation,
    change,
    fail,
  ]);

  useEffect(() => {
    try {
      current.current?.updateSettings({ maxFps, maxKbps });
    } catch (cause) {
      queueMicrotask(() => fail(cause));
    }
  }, [maxFps, maxKbps, fail]);

  useLayoutEffect(() => {
    if (viewOnly) current.current?.closeKeyboard();
  }, [viewOnly]);

  const controls = useMemo((): RemoteDesktopControls => {
    const controlled = () => (latest.current.viewOnly ? null : current.current);
    return {
      focus: () => input?.focus({ preventScroll: true }),
      requestPointerLock: () => {
        if (!input || latest.current.viewOnly) return;
        input.focus({ preventScroll: true });
        Promise.resolve(input.requestPointerLock()).catch((cause: unknown) => {
          fail(new DidideskError("internal", "The browser did not lock the pointer", { cause }));
        });
      },
      reconnect: () => setGeneration((value) => value + 1),
      openKeyboard: () => controlled()?.openKeyboard(),
      closeKeyboard: () => controlled()?.closeKeyboard(),
      pressKey: (code) => controlled()?.pressKey(code),
      toggleModifier: (modifier) => controlled()?.toggleModifier(modifier),
    };
  }, [input, fail]);

  return { videoRef: setVideo, inputRef: setInput, ...snapshot, controls };
}
