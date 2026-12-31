import { randomId } from "@opendesk/grants";
import { type IceServer, isRelayRoute, type Route, type ServerErrorCode } from "@opendesk/protocol";
import type { IceProvider, IceProviders } from "../ice/provider.ts";
import type { RelayUsage } from "../ice/usage.ts";
import type { RelayLease, RelayLeaseStore } from "../store/relay-leases.ts";
import type { Clock } from "../support/clock.ts";
import { describeError, type Log } from "../support/log.ts";

export const MAX_RELAY_LEASES_PER_MACHINE = 4;
const PAID_SECONDS = 60;
const UNMETERED_SECONDS = 600;
const RETRY_MS = 60_000;

export type WakeAt = (machineId: string, at: number) => Promise<void>;
export type LeaseServices = {
  iceProviders: IceProviders;
  relayUsage: RelayUsage | null;
  relayLeases: RelayLeaseStore;
  clock: Clock;
  log: Log;
};
export type LeaseRequest = {
  route: Route;
  machineId: string;
  accountHash: string;
  userHash: string;
  guardKeys?: string[] | undefined;
};
export type IssuedRoute = { iceServers: IceServer[]; leaseId: string | null };
export type RouteRefusal = Extract<ServerErrorCode, "route-unavailable" | "relay-limit">;

function billedFrom(relayUsage: RelayUsage, dueAt: number, now: Date): number {
  return Math.max(dueAt, relayUsage.periodStart(now));
}

function committedUntil(lease: RelayLease, provider: IceProvider | undefined): number {
  return provider && !provider.revoke ? lease.startedAt + provider.lifetimeSeconds * 1000 : 0;
}

export class RelayLeases {
  readonly #services: LeaseServices;
  readonly #wakeAt: WakeAt;

  constructor(services: LeaseServices, wakeAt: WakeAt) {
    this.#services = services;
    this.#wakeAt = wakeAt;
  }

  async issue(request: LeaseRequest): Promise<IssuedRoute | RouteRefusal> {
    const { route, userHash } = request;
    const provider = this.#services.iceProviders[route];
    if (!provider) return "route-unavailable";
    let leaseId: string | null = null;
    try {
      if (isRelayRoute(route)) {
        leaseId = await this.#open(request, provider);
        if (leaseId === null) return "relay-limit";
      }
      const { iceServers, revocation } = await provider.issue(userHash);
      if (leaseId !== null) await this.#services.relayLeases.setRevocation(leaseId, revocation);
      return { iceServers, leaseId };
    } catch (error) {
      this.#report("ice route failed", route, error);
      if (leaseId !== null) await this.release(leaseId);
      return "route-unavailable";
    }
  }

  async release(leaseId: string, orphaned = false): Promise<void> {
    const { clock, relayLeases, relayUsage, iceProviders } = this.#services;
    const now = clock.now();
    const lease = await relayLeases.end(leaseId, now.getTime());
    if (!lease) return;
    const spentUntil = Math.max(now.getTime(), committedUntil(lease, iceProviders[lease.route]));
    const unused = Math.floor((lease.dueAt - spentUntil) / 1000);
    const revoked = await this.#revoke(lease);
    const lifetime = iceProviders[lease.route]?.lifetimeSeconds ?? 0;
    const ended = orphaned
      ? Math.min(now.getTime(), lease.startedAt + lifetime * 1000)
      : now.getTime();
    if (relayUsage) {
      const overdue = Math.floor((ended - billedFrom(relayUsage, lease.dueAt, now)) / 1000);
      if (overdue > 0)
        await relayUsage.recordOverdue(lease.accountHash, overdue, now, lease.guardKeys);
    }
    const initial =
      relayUsage?.reserveCredentialLifetime && lease.dueAt === lease.startedAt + lifetime * 1000;
    const paid = initial ? lifetime : PAID_SECONDS;
    if (revoked && relayUsage && unused > 0 && unused <= paid) {
      const reservedAt = new Date(lease.dueAt - paid * 1000);
      await relayUsage.giveBack(lease.accountHash, unused, reservedAt, lease.guardKeys);
    }
  }

  async renewDue(machineId: string, isHeld: (leaseId: string) => boolean): Promise<string[]> {
    const now = this.#services.clock.now().getTime();
    const due = await this.#services.relayLeases.listDue(machineId, now);
    const exhausted: string[] = [];
    for (const lease of due) {
      if (lease.endedAt !== null) await this.#revoke(lease);
      else if (!isHeld(lease.id)) await this.release(lease.id, true);
      else if (!(await this.#extend(lease))) exhausted.push(lease.id);
    }
    return exhausted;
  }

  async scheduleNext(machineId: string): Promise<void> {
    const dueAt = await this.#services.relayLeases.nextDue(machineId);
    if (dueAt !== null) await this.#wakeAt(machineId, dueAt);
  }

  async retryLater(machineId: string): Promise<void> {
    await this.#wakeAt(machineId, this.#services.clock.now().getTime() + RETRY_MS);
  }

  async #open(
    { route, machineId, accountHash, guardKeys }: LeaseRequest,
    provider: IceProvider,
  ): Promise<string | null> {
    const { clock, relayLeases, relayUsage } = this.#services;
    const now = clock.now();
    const startedAt = now.getTime();
    const paid =
      provider.revoke && !relayUsage?.reserveCredentialLifetime
        ? PAID_SECONDS
        : Math.max(PAID_SECONDS, provider.lifetimeSeconds);
    const seconds = relayUsage ? paid : UNMETERED_SECONDS;
    const id = randomId();
    const lease = { id, machineId, accountHash, route, startedAt, guardKeys };
    const dueAt = startedAt + seconds * 1000;
    if (!(await relayLeases.open({ ...lease, dueAt }, MAX_RELAY_LEASES_PER_MACHINE))) return null;
    if (relayUsage) {
      const reserved = await relayUsage
        .reserve(accountHash, seconds, now, guardKeys)
        .catch(async (error: unknown) => {
          await relayLeases.remove(id);
          throw error;
        });
      if (!reserved) {
        await relayLeases.remove(id);
        return null;
      }
    }
    await this.scheduleNext(machineId);
    return id;
  }

  async #extend({ id, accountHash, dueAt, guardKeys }: RelayLease): Promise<boolean> {
    const { clock, relayLeases, relayUsage } = this.#services;
    const now = clock.now();
    if (!relayUsage) {
      await relayLeases.setDue(id, now.getTime() + UNMETERED_SECONDS * 1000);
      return true;
    }
    const start = billedFrom(relayUsage, dueAt, now);
    const seconds = Math.floor((now.getTime() - start) / 1000) + PAID_SECONDS;
    const nextDueAt = start + seconds * 1000;
    const reservedAt = new Date(nextDueAt - PAID_SECONDS * 1000);
    if (!(await relayUsage.reserve(accountHash, seconds, reservedAt, guardKeys))) return false;
    await relayLeases.setDue(id, nextDueAt);
    return true;
  }

  async #revoke({ id, machineId, route, revocation, ...lease }: RelayLease): Promise<boolean> {
    const { clock, relayLeases, iceProviders } = this.#services;
    const provider = iceProviders[route];
    const now = clock.now().getTime();
    const expired = provider && now >= lease.startedAt + provider.lifetimeSeconds * 1000;
    if (revocation !== null && provider?.revoke && !expired) {
      try {
        await provider.revoke(revocation);
      } catch (error) {
        this.#report("revoking relay credentials failed", route, error);
        const pause = Math.min(5 * RETRY_MS, Math.max(RETRY_MS, now - (lease.endedAt ?? now)));
        const expiry = lease.startedAt + provider.lifetimeSeconds * 1000;
        await relayLeases.setDue(id, Math.min(expiry, now + pause));
        await this.scheduleNext(machineId);
        return false;
      }
    }
    await relayLeases.remove(id);
    return true;
  }

  #report(message: string, route: Route, error: unknown): void {
    this.#services.log({ level: "error", message, route, error: describeError(error) });
  }
}
