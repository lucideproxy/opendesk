import type { ControlFromHost, GamepadLayout, GamepadStatus } from "@opendesk/protocol";
import type { InputSink } from "../input/sink.ts";
import { GamepadFinder, type FoundGamepad } from "./gamepad-finder.ts";
import { readState } from "./gamepad-state.ts";
import { MappedOutput } from "./mapped-output.ts";
import type { GamepadOutput } from "./output.ts";
import { PacketCounter, VirtualOutput } from "./virtual-output.ts";

const ANSWER_TIMEOUT_MS = 8000;

export type GamepadMode = GamepadLayout | "keyboard";

export type GamepadReport = {
  mode: GamepadMode;
  controller: FoundGamepad["status"];
  host: GamepadStatus | "waiting";
};

export type GamepadCaptureOptions = {
  surface: HTMLElement;
  sink: InputSink;
  movePointer: (dx: number, dy: number) => void;
  changed: (report: GamepadReport) => void;
};

export class GamepadCapture {
  private readonly lifetime = new AbortController();
  private readonly counter = new PacketCounter();
  private finder = new GamepadFinder();
  private mode: GamepadMode | null = null;
  private output: GamepadOutput | null = null;
  private frame: number | undefined;
  private answerTimer: ReturnType<typeof setTimeout> | undefined;
  private report: GamepadReport | null = null;

  constructor(private readonly options: GamepadCaptureOptions) {
    const { ownerDocument } = options.surface;
    const { signal } = this.lifetime;
    const release = () => this.output?.release();
    const view = ownerDocument.defaultView;
    for (const name of ["blur", "pagehide"]) view?.addEventListener(name, release, { signal });
    view?.addEventListener("gamepaddisconnected", () => this.checkController(), { signal });
    ownerDocument.addEventListener("visibilitychange", () => this.releaseUnlessActive(), {
      signal,
    });
  }

  setMode(mode: GamepadMode | null): void {
    if (this.mode === mode || this.lifetime.signal.aborted) return;
    this.stop();
    this.mode = mode;
    if (mode === null) return;
    this.finder = new GamepadFinder();
    const isVirtual = mode !== "keyboard";
    this.publish({
      mode,
      controller: this.finder.find().status,
      host: isVirtual ? "waiting" : "ready",
    });
    this.output = isVirtual ? this.plugIn(mode) : this.map();
    this.poll();
  }

  receive(message: ControlFromHost): void {
    if (message.type !== "gamepad" || message.layout !== this.mode) return;
    this.hearFromHost(message.status);
  }

  forgetHeld(): void {
    this.output?.forgetHeld?.();
  }

  dispose(): void {
    this.stop();
    this.lifetime.abort();
  }

  private plugIn(layout: GamepadLayout): VirtualOutput {
    this.answerTimer = setTimeout(() => this.hearFromHost("unsupported"), ANSWER_TIMEOUT_MS);
    return new VirtualOutput(layout, this.options.sink, this.counter);
  }

  private map(): MappedOutput {
    return new MappedOutput(this.options.sink, this.options.movePointer);
  }

  private stop(): void {
    clearTimeout(this.answerTimer);
    if (this.frame !== undefined) cancelAnimationFrame(this.frame);
    this.frame = undefined;
    this.output?.release();
    this.output?.dispose();
    this.output = null;
    this.mode = null;
    this.report = null;
  }

  private hearFromHost(status: GamepadStatus): void {
    clearTimeout(this.answerTimer);
    if (this.output instanceof VirtualOutput) this.output.setReady(status === "ready");
    if (this.report) this.publish({ ...this.report, host: status });
  }

  private poll(): void {
    this.frame = requestAnimationFrame((now) => {
      this.poll();
      this.forward(now);
    });
  }

  private forward(now: number): void {
    const gamepad = this.checkController();
    if (gamepad && this.isActive()) this.output?.send(readState(gamepad), now);
    else this.output?.release();
  }

  private checkController(): Gamepad | null {
    if (!this.report) return null;
    const { status, gamepad } = this.finder.find();
    if (!gamepad) this.output?.release();
    this.publish({ ...this.report, controller: status });
    return gamepad;
  }

  private releaseUnlessActive(): void {
    if (!this.isActive()) this.output?.release();
  }

  private isActive(): boolean {
    const { surface } = this.options;
    const { ownerDocument } = surface;
    return !ownerDocument.hidden && ownerDocument.hasFocus() && !surface.closest("[inert]");
  }

  private publish(report: GamepadReport): void {
    const { report: last } = this;
    if (last && last.controller === report.controller && last.host === report.host) return;
    this.report = report;
    this.options.changed(report);
  }
}
