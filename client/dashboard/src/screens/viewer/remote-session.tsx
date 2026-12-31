import type { Machine } from "@opendesk/protocol";
import {
  type GamepadMode,
  type GamepadReport,
  type KeyboardState,
  type NoticeCode,
  type OpenDeskError,
  RemoteDesktop,
  type RemoteDesktopHandle,
  type Route,
  type SessionState,
  type SessionStats,
  type SoundState,
} from "@opendesk/react";
import { Keyboard } from "lucide-react";
import { useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { confirmSession } from "../../api/session-check.ts";
import type { StatusTone } from "../../components/status.tsx";
import { ROUTE_NAMES } from "../../lib/routes.ts";
import type { ViewerCredentials } from "../../sdk.ts";
import { KeyRow } from "./key-row.tsx";
import { SessionBanners } from "./session-banners.tsx";
import { StatsPanel } from "./stats-panel.tsx";
import { describeState, mayBeSignedOut } from "./status-copy.ts";
import { StatusOverlay } from "./status-overlay.tsx";
import { useStreamChoices } from "./stream-choices.ts";
import { Toolbar } from "./toolbar.tsx";
import { useAutoHide } from "./use-auto-hide.ts";
import { useFullscreen } from "./use-fullscreen.ts";
import { useVisibleArea } from "./use-visible-area.ts";

const REVEAL_EDGE_PX = 8;
const SAMPLES_KEPT = 40;

function connectionSummary(state: SessionState): { tone: StatusTone; word: string } {
  if (state.status === "connecting") return { tone: "busy", word: "Connecting" };
  if (state.status === "reconnecting") return { tone: "busy", word: "Reconnecting" };
  if (state.status === "closed") return { tone: "idle", word: "Not connected" };
  const route = ROUTE_NAMES[state.route];
  const relayedDirect = state.route === "direct" && state.relayed;
  return { tone: "ok", word: relayedDirect ? "Direct, relayed" : route };
}

type RemoteSessionProps = {
  machine: Machine;
  credentials: ViewerCredentials;
  routes: readonly Route[];
  onSignOut: () => Promise<void>;
};

export function RemoteSession(props: RemoteSessionProps) {
  const { machine, credentials, routes, onSignOut } = props;
  const stage = useRef<HTMLElement>(null);
  const desktop = useRef<RemoteDesktopHandle>(null);
  const exit = useRef<HTMLSpanElement>(null);
  const [state, setState] = useState<SessionState>({ status: "connecting", route: null });
  const [attempted, setAttempted] = useState<Route[]>([]);
  const [samples, setSamples] = useState<SessionStats[]>([]);
  const [notice, setNotice] = useState<NoticeCode | null>(null);
  const [problem, setProblem] = useState<OpenDeskError | null>(null);
  const [viewOnly, setViewOnly] = useState(false);
  const stream = useStreamChoices(state.status === "connected");
  const [qualityOpen, setQualityOpen] = useState(false);
  const [statsOpen, setStatsOpen] = useState(false);
  const [gamepad, setGamepad] = useState<GamepadMode | null>(null);
  const [gamepadReport, setGamepadReport] = useState<GamepadReport | null>(null);
  const [gamepadOpen, setGamepadOpen] = useState(false);
  const [sound, setSound] = useState<SoundState>({ available: false, muted: true });
  const triedSound = useRef(false);
  const muteKey = `opendesk.muted.${machine.id}`;
  function followSound(next: SoundState) {
    setSound(next);
    if (!next.available || triedSound.current) return;
    triedSound.current = true;
    try {
      if (localStorage.getItem(muteKey) === "yes") return;
    } catch {
      return;
    }
    if (next.muted) desktop.current?.setMuted(false);
  }
  const [keyboard, setKeyboard] = useState<KeyboardState>({ open: false, modifiers: [] });
  const toolbar = useAutoHide(state.status !== "connected" || qualityOpen || gamepadOpen);
  const fullscreen = useFullscreen(stage);
  const visibleArea = useVisibleArea(keyboard.open);
  const canType = state.status === "connected" && state.canControl && !viewOnly;
  const copy = describeState(state, machine.name);
  const summary = connectionSummary(state);

  const focusScreen = () => desktop.current?.focus();
  const settle = (code: OpenDeskError["code"]) =>
    setProblem((current) => (current?.code === code ? null : current));

  function follow(next: SessionState) {
    setState(next);
    if (next.status === "connected") {
      setAttempted([]);
      toolbar.reveal();
      focusScreen();
      return;
    }
    setSamples([]);
    setGamepadReport(null);
    stream.reset();
    if (next.status === "closed") {
      if (mayBeSignedOut(next.reason)) void confirmSession();
      return;
    }
    const { route } = next;
    setAttempted((earlier) => {
      if (route === null) return [];
      return earlier.includes(route) ? earlier : [...earlier, route];
    });
  }

  return (
    <main
      ref={stage}
      style={visibleArea}
      className="fixed inset-0 flex flex-col overflow-hidden bg-background"
      onPointerMove={(event) => {
        if (event.clientY <= REVEAL_EDGE_PX) toolbar.reveal();
      }}
      onPlayingCapture={() => settle("playback-blocked")}
    >
      <div className="min-h-0 flex-1">
        <RemoteDesktop
          ref={desktop}
          serverUrl={window.location.origin}
          machineId={machine.id}
          hostKey={credentials.hostKey}
          getGrant={credentials.getGrant}
          viewOnly={viewOnly}
          settings={stream.settings}
          gamepad={gamepad}
          scale={stream.choices.scale === "fill" ? "fill" : "fit"}
          label={`Screen of ${machine.name}`}
          onStateChange={follow}
          onStats={(sample) => {
            stream.sample(sample);
            setSamples((earlier) => [...earlier.slice(1 - SAMPLES_KEPT), sample]);
          }}
          onNotice={setNotice}
          onError={setProblem}
          onKeyboardChange={setKeyboard}
          onGamepadChange={setGamepadReport}
          onSoundChange={followSound}
          onKeyboardRelease={() => {
            toolbar.reveal();
            exit.current?.querySelector("a")?.focus();
          }}
        />
      </div>
      {keyboard.open ? (
        <KeyRow
          platform={machine.platform}
          modifiers={keyboard.modifiers}
          onPress={(code) => desktop.current?.pressKey(code)}
          onModifier={(modifier) => desktop.current?.toggleModifier(modifier)}
          onClose={() => desktop.current?.closeKeyboard()}
        />
      ) : null}
      {canType && !keyboard.open ? (
        <Button
          variant="outline"
          aria-label="Keyboard"
          className="absolute right-3 bottom-[max(0.75rem,env(safe-area-inset-bottom))] z-20 hidden size-11 bg-popover pointer-coarse:inline-flex dark:bg-popover"
          onClick={() => desktop.current?.openKeyboard()}
        >
          <Keyboard aria-hidden="true" className="size-5" />
        </Button>
      ) : null}
      <Toolbar
        machineName={machine.name}
        connection={summary.word}
        tone={summary.tone}
        visible={toolbar.visible}
        stage={stage}
        exitRef={exit}
        viewOnly={viewOnly}
        canControl={state.status !== "connected" || state.canControl}
        sound={sound}
        choices={stream.choices}
        qualityOpen={qualityOpen}
        statsOpen={statsOpen}
        gamepad={{
          machineName: machine.name,
          platform: machine.platform,
          mode: gamepad,
          report: gamepadReport,
          open: gamepadOpen,
          onMode: setGamepad,
          onOpen: setGamepadOpen,
        }}
        fullscreen={fullscreen}
        onViewOnly={setViewOnly}
        onChoose={stream.choose}
        onQuality={setQualityOpen}
        onPointerLock={() => desktop.current?.requestPointerLock()}
        onMute={(muted) => {
          settle("sound-blocked");
          desktop.current?.setMuted(muted);
          try {
            if (muted) localStorage.setItem(muteKey, "yes");
            else localStorage.removeItem(muteKey);
          } catch {
            return;
          }
        }}
        onStats={setStatsOpen}
        onDone={focusScreen}
      />
      {toolbar.visible ? null : (
        <button
          type="button"
          aria-label="Show controls"
          className="absolute top-0 left-1/2 z-20 flex h-5 w-20 -translate-x-1/2 cursor-pointer justify-center pointer-coarse:h-9 pointer-coarse:w-28"
          onClick={toolbar.reveal}
        >
          <span aria-hidden="true" className="h-1 w-12 rounded-b-full bg-ring" />
        </button>
      )}
      {statsOpen && state.status === "connected" ? <StatsPanel samples={samples} /> : null}
      {state.status === "connected" ? (
        <SessionBanners
          machineName={machine.name}
          notice={notice}
          problem={problem}
          onDismiss={() => {
            setNotice(null);
            setProblem(null);
          }}
        />
      ) : null}
      {copy ? (
        <StatusOverlay
          copy={copy}
          machineId={machine.id}
          state={state}
          routes={routes}
          attempted={attempted}
          onSignOut={onSignOut}
          onRetry={() => {
            setProblem(null);
            setNotice(null);
            setAttempted([]);
            desktop.current?.reconnect();
          }}
        />
      ) : null}
    </main>
  );
}
