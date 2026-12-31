import type { Configuration } from "../configuration.ts";
import type { Database } from "../database/database.ts";
import { createIceProviders } from "../ice/providers.ts";
import type { RateLimiter } from "../limits/limiter.ts";
import { listMachineIssuers } from "../store/issuers.ts";
import { recordMachineSeen } from "../store/machines.ts";
import { createRelayLeaseStore } from "../store/relay-leases.ts";
import { createStoredRelayUsage } from "../store/relay-usage.ts";
import type { Clock } from "../support/clock.ts";
import type { Log } from "../support/log.ts";
import { createSecurityEvents } from "../support/security-events.ts";
import { confirmGrant } from "./admission.ts";
import type { RoomServices } from "./room.ts";

export type RoomDependencies = {
  configuration: Configuration;
  database: Database;
  limiter: RateLimiter;
  clock: Clock;
  log: Log;
};

export function createRoomServices(dependencies: RoomDependencies): RoomServices {
  const { configuration, database, limiter, clock, log } = dependencies;
  const { routes, routeTimeoutMs, relayMinutesPerMonth, relayTotalMinutesPerMonth } = configuration;
  const accountLimit = relayMinutesPerMonth ?? relayTotalMinutesPerMonth;
  return {
    routes,
    routeTimeoutMs,
    limiter,
    clock,
    log,
    events: createSecurityEvents({ configuration, clock, log }),
    iceProviders: createIceProviders(configuration, clock),
    relayLeases: createRelayLeaseStore(database),
    relayUsage:
      accountLimit === null
        ? null
        : createStoredRelayUsage(
            database,
            accountLimit * 60,
            relayTotalMinutesPerMonth === null ? null : relayTotalMinutesPerMonth * 60,
          ),
    confirmGrant: (viewer, grant) => confirmGrant({ database, clock }, viewer, grant),
    machineIssuers: (machineId) => listMachineIssuers(database, machineId, clock.now()),
    machineSeen: (machineId, at, formFactor) =>
      recordMachineSeen(database, machineId, at, formFactor),
  };
}
