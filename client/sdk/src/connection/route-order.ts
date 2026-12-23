import { Route } from "@opendesk/protocol";
import { is } from "valibot";

const REMEMBERED_FOR_MS = 10 * 60_000;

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
  return `opendesk.route.${machineId}`;
}

export function recallRoute(machineId: string): Route | null {
  try {
    const [route, rememberedAt] = (localStorage.getItem(storageKey(machineId)) ?? "").split(" ");
    const age = Date.now() - Number(rememberedAt);
    return is(Route, route) && age >= 0 && age < REMEMBERED_FOR_MS ? route : null;
  } catch {
    return null;
  }
}

export function rememberRoute(machineId: string, route: Route): boolean {
  try {
    localStorage.setItem(storageKey(machineId), `${route} ${Date.now()}`);
    return true;
  } catch {
    return false;
  }
}
