import type { Machine, ReplaceMachineRequest } from "@opendesk/protocol";
import type { PairedMachine } from "../sdk.ts";
import { request } from "./http.ts";

const path = (id: string) => `/api/machines/${encodeURIComponent(id)}`;

export const listMachines = () => request<Machine[]>("GET", "/api/machines");
export const renameMachine = (id: string, name: string) =>
  request<Machine>("PATCH", path(id), { name });
export const removeMachine = (id: string) => request<undefined>("DELETE", path(id));
export const endSessions = (id: string) => request<undefined>("DELETE", `${path(id)}/sessions`);

export async function replaceOfflineMachine(
  expectedUserId: string,
  previous: Machine,
  current: PairedMachine,
  signal: AbortSignal,
): Promise<boolean> {
  const { id, hostKey, name, lastSeenAt } = previous;
  const body: ReplaceMachineRequest = {
    expectedUserId,
    previous: { id, hostKey, name, lastSeenAt },
    hostKey: current.hostKey,
  };
  const endpoint = `${path(current.machineId)}/replace`;
  const deadline = Date.now() + 12_000;
  while (!signal.aborted && Date.now() < deadline) {
    const response = await request<{ status: string }>("POST", endpoint, body);
    if (response.status !== "waiting") return response.status === "replaced";
    await new Promise((resolve) => setTimeout(resolve, 1000));
  }
  return false;
}
