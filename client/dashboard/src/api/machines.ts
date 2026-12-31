import type { Machine, ReplaceMachineRequest } from "@opendesk/protocol";
import type { PairedMachine } from "../sdk.ts";
import { request, RequestError } from "./http.ts";

const path = (id: string) => `/api/machines/${encodeURIComponent(id)}`;

export const listMachines = (expectedUserId: string) =>
  request<Machine[]>("GET", "/api/machines", { expectedUserId });
export const renameMachine = (id: string, name: string, expectedUserId: string) =>
  request<Machine>("PATCH", path(id), { body: { name }, expectedUserId });
export const removeMachine = (id: string, expectedUserId: string) =>
  request<undefined>("DELETE", path(id), { expectedUserId });
export const endSessions = (id: string, expectedUserId: string) =>
  request<undefined>("DELETE", `${path(id)}/sessions`, { expectedUserId });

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
  const deadline = AbortSignal.any([signal, AbortSignal.timeout(12_000)]);
  while (!deadline.aborted) {
    try {
      const response = await request<{ status: string }>("POST", endpoint, {
        body,
        signal: deadline,
        expectedUserId,
      });
      if (response.status !== "waiting") return response.status === "replaced";
    } catch (error) {
      if (!(error instanceof RequestError)) return false;
      if (error.code === "not-found") {
        const listed = await request<Machine[]>("GET", "/api/machines", {
          signal: deadline,
          expectedUserId,
        });
        return (
          !listed.some((machine) => machine.id === previous.id) &&
          listed.some(
            (machine) => machine.id === current.machineId && machine.hostKey === current.hostKey,
          )
        );
      }
      if (error.code !== "network" && error.code !== "internal") return false;
    }
    await new Promise((resolve) => setTimeout(resolve, 1000));
  }
  return false;
}
