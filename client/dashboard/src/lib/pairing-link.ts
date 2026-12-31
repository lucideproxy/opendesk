import { parseHostLogin } from "@opendesk/protocol";

const KEY = "opendesk:host-login";
const LIFETIME = 5 * 60_000;

export function keepHostLogin(fragment: string): void {
  if (parseHostLogin(fragment)) {
    window.sessionStorage.setItem(KEY, String(Date.now() + LIFETIME) + fragment);
  } else {
    window.sessionStorage.removeItem(KEY);
  }
}

export function takeHostLogin(): string {
  const storage = window.sessionStorage;
  const saved = storage.getItem(KEY);
  storage.removeItem(KEY);
  if (!saved) return "";
  const start = saved.indexOf("#");
  const fragment = saved.slice(start);
  return Number(saved.slice(0, start)) > Date.now() && parseHostLogin(fragment) ? fragment : "";
}
