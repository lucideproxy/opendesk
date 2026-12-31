import type { Project } from "@opendesk/protocol";
import { request } from "./http.ts";

export const listProjects = () => request<Project[]>("GET", "/api/projects");
export const registerProject = (proof: string, name: string, expectedUserId: string) =>
  request<Project>("POST", "/api/projects", { proof, name }, undefined, expectedUserId);
export const removeProject = (key: string) =>
  request<undefined>("DELETE", `/api/projects/${encodeURIComponent(key)}`);
