import {
  jsonLog,
  readConfiguration,
  type RoomDependencies,
  schema,
  systemClock,
} from "@opendesk/server";
import { drizzle } from "drizzle-orm/d1";
import type { WorkerEnvironment } from "./environment.ts";
import { createRateLimiter } from "./rate-limiter.ts";

export function createServices(
  environment: WorkerEnvironment,
  origin = environment.PUBLIC_ORIGIN,
): RoomDependencies {
  return {
    configuration: readConfiguration({ ...environment, PUBLIC_ORIGIN: origin }),
    database: drizzle(environment.DB, { schema }),
    limiter: createRateLimiter(environment),
    clock: systemClock,
    log: jsonLog,
  };
}
