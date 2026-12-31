import type { Device } from "@opendesk/protocol";
import { request } from "./http.ts";

export const listDevices = (expectedUserId: string) =>
  request<Device[]>("GET", "/api/devices", { expectedUserId });
export const registerDevice = (proof: string, label: string, expectedUserId: string) =>
  request<Device>("POST", "/api/devices", {
    expectedUserId,
    body: { expectedUserId, device: { proof, label } },
  });
export const removeDevice = (key: string, expectedUserId: string) =>
  request<undefined>("DELETE", `/api/devices/${encodeURIComponent(key)}`, { expectedUserId });
