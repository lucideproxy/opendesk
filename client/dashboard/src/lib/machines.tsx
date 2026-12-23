import type { Machine } from "@dididesk/protocol";
import { createContext, type ReactNode, use, useCallback } from "react";
import { listMachines } from "../api/machines.ts";
import { loadAuthorizedMachines } from "../sdk.ts";
import { type Resource, useResource } from "./use-resource.ts";

export type MachinesData = { machines: Machine[]; authorized: Set<string> };

const REFRESH_MS = 10_000;

const MachinesContext = createContext<Resource<MachinesData> | null>(null);

export function MachinesProvider({ userId, children }: { userId: string; children: ReactNode }) {
  const load = useCallback(async () => {
    const machines = await listMachines();
    return { machines, authorized: await loadAuthorizedMachines(userId, machines) };
  }, [userId]);
  const resource = useResource(load, REFRESH_MS);
  return <MachinesContext value={resource}>{children}</MachinesContext>;
}

export function useMachines(): Resource<MachinesData> {
  const resource = use(MachinesContext);
  if (!resource) throw new Error("useMachines needs a MachinesProvider above it");
  return resource;
}
