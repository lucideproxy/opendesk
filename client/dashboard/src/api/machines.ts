import type { Machine } from "@dididesk/protocol";
import { request } from "./http.ts";

const path = (id: string) => `/api/machines/${encodeURIComponent(id)}`;

export const listMachines = () => request<Machine[]>("GET", "/api/machines");
export const renameMachine = (id: string, name: string) =>
  request<Machine>("PATCH", path(id), { name });
export const removeMachine = (id: string) => request<undefined>("DELETE", path(id));
export const endSessions = (id: string) => request<undefined>("DELETE", `${path(id)}/sessions`);
