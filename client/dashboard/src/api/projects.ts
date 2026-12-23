import type { Project } from "@dididesk/protocol";
import { request } from "./http.ts";

export const listProjects = () => request<Project[]>("GET", "/api/projects");
export const registerProject = (proof: string, name: string) =>
  request<Project>("POST", "/api/projects", { proof, name });
export const removeProject = (key: string) =>
  request<undefined>("DELETE", `/api/projects/${encodeURIComponent(key)}`);
