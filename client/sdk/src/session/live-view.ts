import type { CursorState } from "../cursor/cursor-state.ts";
import { CursorView } from "../cursor/cursor-view.ts";
import type { ControlFromHost } from "@opendesk/protocol";
import type { OpenConnection } from "../connection/connection.ts";
import {
  GamepadCapture,
  type GamepadMode,
  type GamepadReport,
} from "../gamepad/gamepad-capture.ts";
import type { Size } from "../input/content-box.ts";
import { InputCapture } from "../input/input-capture.ts";
import { PictureZoom } from "../input/picture-zoom.ts";
import type { KeyboardState, ScreenKeyboard } from "../input/screen-keyboard.ts";
import type { InputSink } from "../input/sink.ts";
import type { DataMeter } from "../stats/data-meter.ts";
import { type SessionStats, StatsMonitor } from "../stats/stats-monitor.ts";

export type LiveViewOptions = {
  connection: OpenConnection;
  cursor: CursorState;
  video: HTMLVideoElement;
  input: HTMLElement | null;
  display: () => Size | null;
  statsIntervalMs: number;
  meter: DataMeter;
  emitStats: (stats: SessionStats) => void;
  keyboardChanged: (state: KeyboardState) => void;
  gamepadChanged: (report: GamepadReport) => void;
  report: (error: unknown) => void;
};

export class LiveView {
  private readonly stats: StatsMonitor;
  private readonly capture: InputCapture | null;
  private readonly gamepad: GamepadCapture | null;
  private readonly cursorView: CursorView;
  private readonly zoom: PictureZoom;

  constructor(options: LiveViewOptions) {
    const { connection, cursor, video, input, display, statsIntervalMs, emitStats, report } =
      options;
    const { peer, route, canControl } = connection;
    this.zoom = new PictureZoom(video, display);
    this.stats = new StatsMonitor({
      peer,
      route,
      intervalMs: statsIntervalMs,
      meter: options.meter,
      emit: emitStats,
      fail: report,
    });
    const controlled = canControl ? input : null;
    this.cursorView = new CursorView({
      state: cursor,
      video,
      controlled,
      display,
      frame: () => this.zoom.frame(),
      fail: report,
    });
    this.zoom.onChange = () => this.cursorView.refresh();
    const sink: InputSink = {
      sendControl: (message) => {
        peer.channels.sendControl(message);
        if (message.type === "release") this.gamepad?.forgetHeld();
      },
      sendPointer: (packet) => peer.channels.sendPointer(packet),
    };
    this.capture = controlled
      ? new InputCapture({
          surface: controlled,
          video,
          display,
          hostWidth: () => cursor.displayWidth,
          zoom: this.zoom,
          keyboardChanged: options.keyboardChanged,
          report,
          sink,
        })
      : null;
    this.gamepad = controlled
      ? new GamepadCapture({
          surface: controlled,
          sink,
          movePointer: (dx, dy) => {
            this.cursorView.showHostPosition();
            this.capture?.movePointer(dx, dy);
          },
          changed: options.gamepadChanged,
        })
      : null;
  }

  get keyboard(): ScreenKeyboard | null {
    return this.capture?.screenKeyboard ?? null;
  }

  setGamepad(mode: GamepadMode | null): void {
    this.gamepad?.setMode(mode);
  }

  receive(message: ControlFromHost): void {
    this.stats.receive(message);
    this.gamepad?.receive(message);
  }

  dispose(): void {
    this.gamepad?.dispose();
    this.capture?.dispose();
    this.zoom.dispose();
    this.cursorView.dispose();
    this.stats.dispose();
  }
}
