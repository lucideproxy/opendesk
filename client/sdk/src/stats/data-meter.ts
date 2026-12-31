import { readTransports, type TransportCounters } from "./report.ts";

export type DataUsage = { receivedBytes: number; sentBytes: number };

function increase(now: number, before: number): number {
  return now >= before ? now - before : now;
}

export class DataMeter {
  private readonly previous = new Map<string, TransportCounters>();
  private total: DataUsage | null = null;

  get usage(): DataUsage | null {
    return this.total;
  }

  startConnection(): void {
    this.previous.clear();
  }

  record(report: RTCStatsReport): void {
    for (const counters of readTransports(report)) {
      const before = this.previous.get(counters.id);
      if (before && counters.at <= before.at) continue;
      this.previous.set(counters.id, counters);
      this.total = {
        receivedBytes:
          (this.total?.receivedBytes ?? 0) +
          increase(counters.receivedBytes, before?.receivedBytes ?? 0),
        sentBytes:
          (this.total?.sentBytes ?? 0) + increase(counters.sentBytes, before?.sentBytes ?? 0),
      };
    }
  }
}
