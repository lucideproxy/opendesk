import type { Route } from "@opendesk/protocol";
import * as v from "valibot";
import type { Clock } from "./clock.ts";
import type { Log } from "./log.ts";
import { sha256 } from "./secrets.ts";

export const SECURITY_EVENT_MODES = ["off", "hashed", "ip"] as const;
export type SecurityEventMode = (typeof SECURITY_EVENT_MODES)[number];

const PERIOD_MS = 60_000;
export const MAX_EVENTS_PER_KIND = 300;
export const MAX_EVENTS_PER_SOURCE = 60;

const MAPPED_IPV4 = /^::ffff:(?=\d+\.)/i;
const Address = v.pipe(v.string(), v.maxLength(45), v.excludes("%"), v.ip());

export type AuthEventName = "auth.sign-in" | "auth.sign-up";
export type AuthOutcome = "succeeded" | "unconfirmed" | "refused" | "rate-limited" | "failed";
export type Identity = { userHash: string; accountHash: string };
type Occurrence =
  | ({ event: AuthEventName; outcome: AuthOutcome } & Partial<Identity>)
  | ({ event: "viewer.admitted" } & Identity)
  | ({ event: "session.route-issued"; route: Route } & Identity)
  | ({ event: "session.relay-limit"; route?: Route } & Identity);
export type SecurityEvent = Occurrence & { source: string; address?: string | undefined };

export type SecurityEvents = {
  readonly enabled: boolean;
  loggableAddress(address: string): string | undefined;
  record(event: SecurityEvent): void;
};

export async function identifyUser(userId: string): Promise<Identity> {
  const hash = await sha256(`user\n${userId}`);
  return { userHash: hash, accountHash: hash };
}

export function createEventBudget() {
  let period = 0;
  let counts = new Map<string, number>();

  function take(key: string, limit: number): boolean {
    const count = counts.get(key) ?? 0;
    if (count >= limit) return false;
    counts.set(key, count + 1);
    return true;
  }

  return {
    startPeriod(now: Date): void {
      const current = Math.floor(now.getTime() / PERIOD_MS);
      if (current === period) return;
      period = current;
      counts = new Map();
    },
    take,
    isSpent: (key: string, limit: number) => (counts.get(key) ?? 0) >= limit,
  };
}
export type EventBudget = ReturnType<typeof createEventBudget>;

const processBudget = createEventBudget();

type SecurityEventServices = {
  configuration: { securityEvents: SecurityEventMode };
  clock: Clock;
  log: Log;
};

export function createSecurityEvents(
  { configuration, clock, log }: SecurityEventServices,
  budget: EventBudget = processBudget,
): SecurityEvents {
  const mode = configuration.securityEvents;

  function loggableAddress(address: string): string | undefined {
    if (mode !== "ip") return undefined;
    const plain = address.replace(MAPPED_IPV4, "");
    return v.is(Address, plain) ? plain.toLowerCase() : undefined;
  }

  return {
    enabled: mode !== "off",
    loggableAddress,
    record(occurrence) {
      if (mode === "off") return;
      const { event, source, address, userHash, accountHash } = occurrence;
      const outcome = "outcome" in occurrence ? occurrence.outcome : undefined;
      const route = "route" in occurrence ? occurrence.route : undefined;
      const kind = outcome ? `${event} ${outcome}` : event;
      const now = clock.now();
      const entry = { level: "info", message: "security event", at: now.toISOString() } as const;
      const repeats = outcome === "rate-limited" ? 1 : MAX_EVENTS_PER_SOURCE;

      budget.startPeriod(now);
      const admitted =
        !budget.isSpent(kind, MAX_EVENTS_PER_KIND) && budget.take(`${kind}\n${source}`, repeats);
      if (admitted) {
        budget.take(kind, MAX_EVENTS_PER_KIND);
        const ip = address === undefined ? undefined : loggableAddress(address);
        log({ ...entry, event, outcome, route, userHash, accountHash, ip });
      } else if (budget.take(`suppressed\n${kind}`, 1)) {
        log({ ...entry, event: "events.suppressed", suppressed: kind });
      }
    },
  };
}
