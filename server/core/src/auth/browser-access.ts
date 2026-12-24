import type { Database } from "../database/database.ts";
import type { SignalingHub } from "../signaling/hub.ts";
import {
  deleteDevicesOfSession,
  deleteSignedOutDevice,
  endSessionOfDevice,
  listSignedOutDevices,
  type OwnedKey,
} from "../store/devices.ts";
import { listMachines } from "../store/machines.ts";
import { settleAll } from "../support/settle.ts";

export type AccessServices = { database: Database; hub: Pick<SignalingHub, "disconnectIssuer"> };

async function disconnectKeys(
  { database, hub }: AccessServices,
  userId: string,
  keys: readonly string[],
): Promise<void> {
  if (keys.length === 0) return;
  const machines = await listMachines(database, { kind: "user", userId });
  await settleAll(
    machines.flatMap((machine) => keys.map((key) => hub.disconnectIssuer(machine.id, key))),
  );
}

async function forgetBrowser(services: AccessServices, browser: OwnedKey): Promise<void> {
  await disconnectKeys(services, browser.userId, [browser.key]);
  await deleteSignedOutDevice(services.database, browser);
}

export async function forgetSignedOutBrowsers(services: AccessServices): Promise<void> {
  const browsers = await listSignedOutDevices(services.database);
  await settleAll(browsers.map((browser) => forgetBrowser(services, browser)));
}

export async function removeAccessOfSession(
  services: AccessServices,
  session: { id: string; userId: string },
): Promise<void> {
  const keys = await deleteDevicesOfSession(services.database, session.id);
  await disconnectKeys(services, session.userId, keys);
}

export async function signOutBrowser(
  services: AccessServices,
  browser: OwnedKey,
): Promise<boolean> {
  const sessionId = await endSessionOfDevice(services.database, browser);
  const keys = sessionId ? await deleteDevicesOfSession(services.database, sessionId) : [];
  await disconnectKeys(services, browser.userId, [...new Set([browser.key, ...keys])]);
  return sessionId !== null;
}
