import type { ControlFromHost, Route } from "@dididesk/protocol";
import type { Peer } from "../connection/peer.ts";
import { isRelayed, readTotals, type StreamTotals } from "./report.ts";
import { RoundTrip } from "./round-trip.ts";

export type SessionStats = {
  route: Route;
  relayed: boolean;
  roundTripMs: number | null;
  fps: number;
  kbps: number;
  packetsLost: number;
  jitterBufferMs: number | null;
  decodeMs: number | null;
  encodeMs: number | null;
  width: number;
  height: number;
};

export type StatsMonitorOptions = {
  peer: Peer;
  route: Route;
  intervalMs: number;
  emit: (stats: SessionStats) => void;
  fail: (error: unknown) => void;
};

function millisecondsPerFrame(seconds: number, frames: number): number | null {
  return frames > 0 ? (seconds * 1000) / frames : null;
}

export class StatsMonitor {
  private readonly roundTrip = new RoundTrip();
  private readonly timer: ReturnType<typeof setInterval>;
  private previous: StreamTotals | null = null;
  private encodeMs: number | null = null;
  private isDisposed = false;

  constructor(private readonly options: StatsMonitorOptions) {
    this.timer = setInterval(() => this.sample(), options.intervalMs);
    this.ping();
  }

  receive(message: ControlFromHost): void {
    if (message.type === "pong") this.roundTrip.finish(message.id);
    if (message.type === "stats") this.encodeMs = message.encodeMs;
  }

  ping(): void {
    this.options.peer.channels.sendControl({ type: "ping", ...this.roundTrip.start() });
  }

  dispose(): void {
    this.isDisposed = true;
    clearInterval(this.timer);
  }

  private sample(): void {
    this.ping();
    this.options.peer
      .readStats()
      .then((report) => {
        if (report && !this.isDisposed) this.publish(report);
      })
      .catch((error: unknown) => {
        if (!this.isDisposed) this.options.fail(error);
      });
  }

  private publish(report: RTCStatsReport): void {
    const totals = readTotals(report);
    if (!totals) return;
    const before = this.previous;
    this.previous = totals;
    if (!before || totals.at <= before.at) return;
    this.options.emit({
      route: this.options.route,
      relayed: isRelayed(report),
      roundTripMs: this.roundTrip.milliseconds,
      fps: totals.fps,
      kbps: ((totals.bytes - before.bytes) * 8) / (totals.at - before.at),
      packetsLost: totals.packetsLost,
      jitterBufferMs: millisecondsPerFrame(
        totals.bufferSeconds - before.bufferSeconds,
        totals.framesEmitted - before.framesEmitted,
      ),
      decodeMs: millisecondsPerFrame(
        totals.decodeSeconds - before.decodeSeconds,
        totals.framesDecoded - before.framesDecoded,
      ),
      encodeMs: this.encodeMs,
      width: totals.width,
      height: totals.height,
    });
  }
}
