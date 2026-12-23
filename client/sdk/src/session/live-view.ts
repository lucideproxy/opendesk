import type { CursorState } from "../cursor/cursor-state.ts";
import { CursorView } from "../cursor/cursor-view.ts";
import type { ControlFromHost } from "@dididesk/protocol";
import type { OpenConnection } from "../connection/connection.ts";
import type { Size } from "../input/content-box.ts";
import { InputCapture } from "../input/input-capture.ts";
import { PictureZoom } from "../input/picture-zoom.ts";
import type { KeyboardState, ScreenKeyboard } from "../input/screen-keyboard.ts";
import { type SessionStats, StatsMonitor } from "../stats/stats-monitor.ts";

export type LiveViewOptions = {
  connection: OpenConnection;
  cursor: CursorState;
  video: HTMLVideoElement;
  input: HTMLElement | null;
  display: () => Size | null;
  statsIntervalMs: number;
  emitStats: (stats: SessionStats) => void;
  keyboardChanged: (state: KeyboardState) => void;
  report: (error: unknown) => void;
};

export class LiveView {
  private readonly stats: StatsMonitor;
  private readonly capture: InputCapture | null;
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
    this.capture = controlled
      ? new InputCapture({
          surface: controlled,
          video,
          display,
          hostWidth: () => cursor.displayWidth,
          zoom: this.zoom,
          keyboardChanged: options.keyboardChanged,
          report,
          sink: {
            sendControl: (message) => peer.channels.sendControl(message),
            sendPointer: (packet) => peer.channels.sendPointer(packet),
          },
        })
      : null;
  }

  get keyboard(): ScreenKeyboard | null {
    return this.capture?.screenKeyboard ?? null;
  }

  receive(message: ControlFromHost): void {
    this.stats.receive(message);
  }

  dispose(): void {
    this.capture?.dispose();
    this.zoom.dispose();
    this.cursorView.dispose();
    this.stats.dispose();
  }
}
