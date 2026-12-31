import { delay } from "../delay.ts";
import { type DataCounters, type DataSource, readCounters } from "./report.ts";

export type DataUsage = { receivedBytes: number; sentBytes: number };

const SOURCES: readonly DataSource[] = ["transport", "candidate-pair"];
const FINAL_READING_TIMEOUT_MS = 1000;

export class ConnectionMeter {
  private readonly previous = new Map<string, DataCounters>();
  private source: DataSource | undefined;

  constructor(private readonly add: (moved: DataUsage) => void) {}

  async read(connection: RTCPeerConnection): Promise<RTCStatsReport> {
    const report = await connection.getStats();
    this.record(report);
    return report;
  }

  record(report: RTCStatsReport): void {
    this.source ??= SOURCES.find((source) => readCounters(report, source).length > 0);
    if (!this.source) return;
    for (const counters of readCounters(report, this.source)) {
      const before = this.previous.get(counters.id);
      if (before && counters.at <= before.at) continue;
      this.previous.set(counters.id, counters);
      this.add({
        receivedBytes: Math.max(0, counters.receivedBytes - (before?.receivedBytes ?? 0)),
        sentBytes: Math.max(0, counters.sentBytes - (before?.sentBytes ?? 0)),
      });
    }
  }
}

export class DataMeter {
  private readonly finalReadings = new Set<Promise<unknown>>();
  private total: DataUsage | null = null;

  get usage(): DataUsage | null {
    return this.total;
  }

  startConnection(): ConnectionMeter {
    return new ConnectionMeter(({ receivedBytes, sentBytes }) => {
      this.total = {
        receivedBytes: (this.total?.receivedBytes ?? 0) + receivedBytes,
        sentBytes: (this.total?.sentBytes ?? 0) + sentBytes,
      };
    });
  }

  finishWith(reading: Promise<unknown>): void {
    const settled = reading
      .catch(() => null)
      .finally(() => {
        this.finalReadings.delete(settled);
      });
    this.finalReadings.add(settled);
  }

  async settled(): Promise<void> {
    if (this.finalReadings.size === 0) return;
    const timeout = new AbortController();
    await Promise.race([
      Promise.all(this.finalReadings),
      delay(FINAL_READING_TIMEOUT_MS, timeout.signal),
    ]);
    timeout.abort();
  }
}
