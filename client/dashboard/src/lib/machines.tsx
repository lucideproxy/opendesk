import type { Machine } from "@opendesk/protocol";
import { createContext, type ReactNode, use } from "react";
import { listMachines } from "../api/machines.ts";
import { type Resource, useResource } from "./use-resource.ts";

const REFRESH_MS = 10_000;

const MachinesContext = createContext<Resource<Machine[]> | null>(null);

export function MachinesProvider({ children }: { children: ReactNode }) {
  const resource = useResource(listMachines, REFRESH_MS);
  return <MachinesContext value={resource}>{children}</MachinesContext>;
}

export function useMachines(): Resource<Machine[]> {
  const resource = use(MachinesContext);
  if (!resource) throw new Error("useMachines needs a MachinesProvider above it");
  return resource;
}
