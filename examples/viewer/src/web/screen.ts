import type { Account, Machine, Session } from "@opendesk/client/account";
import { element, show } from "./elements.ts";

const screen = element("screen", HTMLElement);
const status = element("status", HTMLElement);
const video = element("video", HTMLVideoElement);

let current: Session | null = null;

export function openScreen(account: Account, machine: Machine, viewOnly: boolean): void {
  current?.close();
  const session = account.connect(machine, { video, input: screen, viewOnly });
  current = session;
  status.textContent = `${machine.name}: ${session.state.status}`;
  session.on("state", (state) => {
    const detail = state.status === "closed" ? `closed (${state.reason})` : state.status;
    status.textContent = `${machine.name}: ${detail}`;
  });
  session.on("error", (error) => console.warn(error.code, error));
  show("viewer");
  screen.focus();
}

export function closeScreen(): void {
  current?.close();
  current = null;
}

export function releaseKeyboardOnShortcut(): void {
  screen.addEventListener(
    "keydown",
    (event) => {
      if (!(event.ctrlKey && event.altKey && event.shiftKey && event.code === "KeyM")) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      screen.blur();
    },
    { capture: true },
  );
}
