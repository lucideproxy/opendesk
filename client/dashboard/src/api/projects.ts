import type { Project } from "@opendesk/protocol";
import { request } from "./http.ts";

export const listProjects = (expectedUserId: string) =>
  request<Project[]>("GET", "/api/projects", { expectedUserId });
export const registerProject = (proof: string, name: string, expectedUserId: string) =>
  request<Project>("POST", "/api/projects", { body: { proof, name }, expectedUserId });
export const removeProject = (key: string, expectedUserId: string) =>
  request<undefined>("DELETE", `/api/projects/${encodeURIComponent(key)}`, { expectedUserId });
