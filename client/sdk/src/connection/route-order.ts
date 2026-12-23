import { Route } from "@dididesk/protocol";
import { is } from "valibot";

export function orderRoutes(
  offered: readonly Route[],
  preferred: readonly Route[] | undefined,
  lastWorking: Route | null,
): Route[] {
  const allowed = preferred ? preferred.filter((route) => offered.includes(route)) : offered;
  const unique = [...new Set(allowed)];
  if (!lastWorking || !unique.includes(lastWorking)) return unique;
  return [lastWorking, ...unique.filter((route) => route !== lastWorking)];
}

function storageKey(machineId: string): string {
  return `dididesk.route.${machineId}`;
}

export function recallRoute(machineId: string): Route | null {
  try {
    const stored = localStorage.getItem(storageKey(machineId));
    return is(Route, stored) ? stored : null;
  } catch {
    return null;
  }
}

export function rememberRoute(machineId: string, route: Route): boolean {
  try {
    localStorage.setItem(storageKey(machineId), route);
    return true;
  } catch {
    return false;
  }
}
