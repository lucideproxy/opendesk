import { useSyncExternalStore } from "react";

export const HOME = "/machines";

const NAVIGATED = "dididesk:navigated";

function subscribe(onChange: () => void): () => void {
  window.addEventListener("popstate", onChange);
  window.addEventListener(NAVIGATED, onChange);
  return () => {
    window.removeEventListener("popstate", onChange);
    window.removeEventListener(NAVIGATED, onChange);
  };
}

export function usePathname(): string {
  return useSyncExternalStore(subscribe, () => window.location.pathname);
}

export function navigate(to: string, options: { replace?: boolean } = {}): void {
  window.history[options.replace ? "replaceState" : "pushState"](null, "", to);
  window.dispatchEvent(new Event(NAVIGATED));
}

export type Page =
  | { name: "machines" }
  | { name: "pair" }
  | { name: "settings" }
  | { name: "reset-password" }
  | { name: "verify-email" }
  | { name: "authorize"; machineId: string }
  | { name: "viewer"; machineId: string }
  | { name: "not-found" };

const PLAIN_PAGES = ["machines", "pair", "settings", "reset-password", "verify-email"] as const;

export function matchPage(pathname: string): Page {
  const [section = "", machineId, ...rest] = pathname.split("/").filter(Boolean);
  if (rest.length > 0) return { name: "not-found" };
  if (machineId) {
    if (section === "connect") return { name: "viewer", machineId };
    if (section === "authorize") return { name: "authorize", machineId };
    return { name: "not-found" };
  }
  if (section === "") return { name: "machines" };
  return { name: PLAIN_PAGES.find((page) => page === section) ?? "not-found" };
}
