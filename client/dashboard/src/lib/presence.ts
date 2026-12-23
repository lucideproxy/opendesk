import type { Machine } from "@dididesk/protocol";
import { formatAgo } from "./format.ts";

export function presence(machine: Machine): string {
  if (machine.online) return "Online";
  if (machine.lastSeenAt === null) return "Offline";
  return `Last seen ${formatAgo(machine.lastSeenAt)}`;
}
