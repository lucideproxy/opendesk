import { HOME, matchPage } from "./router.ts";

const KEPT_CODE = "opendesk:pairing-code";

export function keepPairingCode(): void {
  const { pathname, hash } = window.location;
  if (matchPage(pathname).name === "pair" && hash.length > 1) {
    window.sessionStorage.setItem(KEPT_CODE, hash.slice(1));
  }
}

export function forgetPairingCode(): void {
  window.sessionStorage.removeItem(KEPT_CODE);
}

export function pageAfterConfirming(): string {
  const code = window.sessionStorage.getItem(KEPT_CODE);
  return code ? `/pair#${code}` : HOME;
}
