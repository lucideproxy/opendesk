import {
  jsonLog,
  readConfiguration,
  type RoomDependencies,
  schema,
  systemClock,
} from "@dididesk/server";
import { drizzle } from "drizzle-orm/d1";
import type { WorkerEnvironment } from "./environment.ts";
import { createRateLimiter } from "./rate-limiter.ts";

export function createServices(environment: WorkerEnvironment): RoomDependencies {
  return {
    configuration: readConfiguration({ ...environment }),
    database: drizzle(environment.DB, { schema }),
    limiter: createRateLimiter(environment),
    clock: systemClock,
    log: jsonLog,
  };
}
