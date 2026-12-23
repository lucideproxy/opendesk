import { Id, PublicKey, Route } from "@dididesk/protocol";
import { array, is } from "valibot";
import type { GetGrant } from "../connection/grant-source.ts";
import { DidideskError } from "../errors.ts";
import type { StreamSettings } from "../media/settings.ts";
import { requireSecureContext } from "../secure-context.ts";
import { signalingEndpoint } from "../server-url.ts";

export type ConnectOptions = {
  serverUrl: string | URL;
  machineId: string;
  hostKey: string;
  getGrant: GetGrant;
  video: HTMLVideoElement;
  input: HTMLElement | null;
  viewOnly?: boolean | undefined;
  routes?: readonly Route[] | undefined;
  settings?: StreamSettings | undefined;
};

export function checkOptions({ serverUrl, machineId, hostKey, routes }: ConnectOptions): void {
  requireSecureContext();
  if (!is(Id, machineId)) throw new DidideskError("invalid-options", "machineId is not valid");
  if (!is(PublicKey, hostKey)) throw new DidideskError("invalid-options", "hostKey is not valid");
  if (routes && !is(array(Route), routes)) {
    throw new DidideskError("invalid-options", "routes contains an unknown route");
  }
  signalingEndpoint(serverUrl, machineId);
}
