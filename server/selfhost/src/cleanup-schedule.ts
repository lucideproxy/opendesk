import { type AccessServices, type Clock, cleanUp, type Log } from "@opendesk/server";
import { describeError } from "./errors.ts";

const INTERVAL_MS = 60 * 60_000;

export function scheduleCleanup(services: AccessServices, clock: Clock, log: Log) {
  let running = Promise.resolve();
  const run = () => {
    running = cleanUp(services, clock.now()).catch((error: unknown) => {
      log({ level: "error", message: "cleanup failed", error: describeError(error) });
    });
  };
  run();
  const timer = setInterval(run, INTERVAL_MS);
  return async () => {
    clearInterval(timer);
    await running;
  };
}
