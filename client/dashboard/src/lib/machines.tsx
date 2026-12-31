import type { Machine } from "@opendesk/protocol";
import { createContext, type ReactNode, use, useCallback } from "react";
import { listMachines } from "../api/machines.ts";
import { type Resource, useResource } from "./use-resource.ts";

const REFRESH_MS = 10_000;

type MachineList = Resource<Machine[]> & { userId: string };
const MachinesContext = createContext<MachineList | null>(null);

export function MachinesProvider({ children, userId }: { children: ReactNode; userId: string }) {
  const load = useCallback(() => listMachines(userId), [userId]);
  const resource = useResource(load, REFRESH_MS);
  return <MachinesContext value={{ ...resource, userId }}>{children}</MachinesContext>;
}

export function useMachines(): MachineList {
  const resource = use(MachinesContext);
  if (!resource) throw new Error("useMachines needs a MachinesProvider above it");
  return resource;
}
