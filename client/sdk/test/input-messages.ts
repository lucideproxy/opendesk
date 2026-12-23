import type { ControlFromViewer } from "@dididesk/protocol";

const NOT_INPUT: ReadonlySet<ControlFromViewer["type"]> = new Set(["ping", "settings", "viewport"]);

export function inputOnly(messages: readonly ControlFromViewer[]): ControlFromViewer[] {
  return messages.filter(({ type }) => !NOT_INPUT.has(type));
}
