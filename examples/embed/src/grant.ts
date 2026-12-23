import { type SigningKey, signGrant } from "@dididesk/client/server";
import type { Access } from "./shared/api.ts";

export type ViewerGrant = {
  userId: string;
  machineId: string;
  viewerKey: string;
  access: Access;
};

export function signViewerGrant(
  projectKey: SigningKey,
  { userId, machineId, viewerKey, access }: ViewerGrant,
): Promise<string> {
  return signGrant(
    projectKey,
    {
      sub: userId,
      aud: machineId,
      vk: viewerKey,
      perm: access === "control" ? ["view", "control"] : ["view"],
    },
    { ttlSeconds: 120 },
  );
}
