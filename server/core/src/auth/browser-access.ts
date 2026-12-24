import type { Database } from "../database/database.ts";
import type { SignalingHub } from "../signaling/hub.ts";
import { deleteDevicesOfSession, endSessionOfDevice } from "../store/devices.ts";
import { listMachines } from "../store/machines.ts";
import { settleAll } from "../support/settle.ts";

type Services = { database: Database; hub: SignalingHub };

async function disconnectKeys(
  { database, hub }: Services,
  userId: string,
  keys: readonly string[],
): Promise<void> {
  if (keys.length === 0) return;
  const machines = await listMachines(database, { kind: "user", userId });
  await settleAll(
    machines.flatMap((machine) => keys.map((key) => hub.disconnectIssuer(machine.id, key))),
  );
}

export async function removeAccessOfSession(
  services: Services,
  session: { id: string; userId: string },
): Promise<void> {
  const keys = await deleteDevicesOfSession(services.database, session.id);
  await disconnectKeys(services, session.userId, keys);
}

export async function signOutBrowser(
  services: Services,
  browser: { userId: string; key: string },
): Promise<boolean> {
  const sessionId = await endSessionOfDevice(services.database, browser);
  const keys = sessionId ? await deleteDevicesOfSession(services.database, sessionId) : [];
  await disconnectKeys(services, browser.userId, [...new Set([browser.key, ...keys])]);
  return sessionId !== null;
}
