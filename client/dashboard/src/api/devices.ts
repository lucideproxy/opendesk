import type { Device } from "@dididesk/protocol";
import { request } from "./http.ts";

export const listDevices = () => request<Device[]>("GET", "/api/devices");
export const registerDevice = (proof: string, label: string) =>
  request<Device>("POST", "/api/devices", { proof, label });
export const removeDevice = (key: string) =>
  request<undefined>("DELETE", `/api/devices/${encodeURIComponent(key)}`);
