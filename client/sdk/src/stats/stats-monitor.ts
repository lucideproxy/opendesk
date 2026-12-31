import type { ControlFromHost, Route } from "@opendesk/protocol";
import type { Peer } from "../connection/peer.ts";
import type { DataMeter, DataUsage } from "./data-meter.ts";
import { isRelayed, readTotals, type StreamTotals } from "./report.ts";
import { RoundTrip } from "./round-trip.ts";

export type SessionStats = {
  route: Route;
  relayed: boolean;
  roundTripMs: number | null;
  fps: number;
  kbps: number;
  packetsLost: number;
  packetLossRate?: number | null;
  frameDropRate?: number | null;
  sentFps?: number | null;
  renderedFps?: number | null;
  jitterBufferMs: number | null;
  decodeMs: number | null;
  encodeMs: number | null;
  width: number;
  height: number;
  dataUsage?: DataUsage | null;
};

export type StatsMonitorOptions = {
  peer: Peer;
  route: Route;
  intervalMs: number;
  meter: DataMeter;
  emit: (stats: SessionStats) => void;
  fail: (error: unknown) => void;
};

function millisecondsPerFrame(seconds: number, frames: number): number | null {
  return frames > 0 ? (seconds * 1000) / frames : null;
}

function fraction(missed: number, received: number): number | null {
  if (received < 0 || missed < 0 || missed + received === 0) return null;
  return missed / (missed + received);
}

export class StatsMonitor {
  private readonly roundTrip = new RoundTrip();
  private readonly timer: ReturnType<typeof setInterval>;
  private previous: StreamTotals | null = null;
  private host: Extract<ControlFromHost, { type: "stats" }> | null = null;
  private isDisposed = false;

  constructor(private readonly options: StatsMonitorOptions) {
    options.meter.startConnection();
    this.timer = setInterval(() => this.sample(), options.intervalMs);
    this.ping();
  }

  receive(message: ControlFromHost): void {
    if (message.type === "pong") this.roundTrip.finish(message.id);
    if (message.type === "stats") this.host = message;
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
    this.options.meter.record(report);
    const totals = readTotals(report);
    if (!totals) return;
    const before = this.previous;
    if (before && totals.at <= before.at) return;
    this.previous = totals;
    if (
      !before ||
      totals.id !== before.id ||
      totals.bytes < before.bytes ||
      totals.framesDecoded < before.framesDecoded
    )
      return;
    const decoded = totals.framesDecoded - before.framesDecoded;
    const elapsed = totals.at - before.at;
    const rendered =
      totals.framesRendered !== null &&
      before.framesRendered !== null &&
      totals.framesRendered >= before.framesRendered
        ? totals.framesRendered - before.framesRendered
        : null;
    const dropped =
      totals.framesDropped !== null && before.framesDropped !== null
        ? totals.framesDropped - before.framesDropped
        : null;
    this.options.emit({
      route: this.options.route,
      relayed: isRelayed(report),
      roundTripMs: this.roundTrip.milliseconds,
      fps: totals.fps ?? (decoded * 1000) / elapsed,
      sentFps: this.host?.fps ?? null,
      renderedFps: rendered === null ? null : (rendered * 1000) / elapsed,
      packetLossRate: fraction(
        totals.packetsLost - before.packetsLost,
        totals.packetsReceived - before.packetsReceived,
      ),
      frameDropRate: dropped === null ? null : fraction(dropped, rendered ?? decoded),
      kbps: ((totals.bytes - before.bytes) * 8) / elapsed,
      packetsLost: totals.packetsLost,
      jitterBufferMs: millisecondsPerFrame(
        totals.bufferSeconds - before.bufferSeconds,
        totals.framesEmitted - before.framesEmitted,
      ),
      decodeMs: millisecondsPerFrame(totals.decodeSeconds - before.decodeSeconds, decoded),
      encodeMs: this.host?.encodeMs ?? null,
      width: totals.width,
      height: totals.height,
      dataUsage: this.options.meter.usage,
    });
  }
}
