import type { IceServer, Route } from "@dididesk/protocol";

export type IceCredentials = { iceServers: IceServer[]; revocation: string | null };
export type IceProvider = {
  lifetimeSeconds: number;
  issue(userHash: string): Promise<IceCredentials>;
  revoke?(revocation: string): Promise<void>;
};
export type IceProviders = Partial<Record<Route, IceProvider>>;
