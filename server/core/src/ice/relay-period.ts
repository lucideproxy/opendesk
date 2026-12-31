export type RelayPeriod = "day" | "month";

export function monthOf(at: Date): string {
  return at.toISOString().slice(0, 7);
}

export function dayOf(at: Date): string {
  return at.toISOString().slice(0, 10);
}

export function periodKey(period: RelayPeriod, at: Date): string {
  return period === "day" ? dayOf(at) : monthOf(at);
}

export function periodStart(period: RelayPeriod, at: Date): number {
  return Date.UTC(at.getUTCFullYear(), at.getUTCMonth(), period === "day" ? at.getUTCDate() : 1);
}

export function nextDayStart(at: Date): Date {
  return new Date(Date.UTC(at.getUTCFullYear(), at.getUTCMonth(), at.getUTCDate() + 1));
}
