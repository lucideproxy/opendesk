import type { Clock, WakeAt } from "@dididesk/server";

export function createAlarms(clock: Clock, ring: (machineId: string) => void) {
  const timers = new Map<string, Timer>();
  let stopped = false;

  const wakeAt: WakeAt = (machineId, at) => {
    if (!stopped) {
      clearTimeout(timers.get(machineId));
      const wait = Math.max(0, at - clock.now().getTime());
      const timer = setTimeout(() => {
        timers.delete(machineId);
        ring(machineId);
      }, wait);
      timers.set(machineId, timer);
    }
    return Promise.resolve();
  };

  return {
    wakeAt,
    stop() {
      stopped = true;
      for (const timer of timers.values()) clearTimeout(timer);
      timers.clear();
    },
  };
}
