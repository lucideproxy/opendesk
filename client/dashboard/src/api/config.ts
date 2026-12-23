import type { ServerConfig } from "@dididesk/protocol";
import { request } from "./http.ts";

export const getServerConfig = () => request<ServerConfig>("GET", "/api/config");
