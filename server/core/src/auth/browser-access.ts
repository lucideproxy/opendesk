import type { Database } from "../database/database.ts";
import type { SignalingHub } from "../signaling/hub.ts";
import {
  deleteSignedOutDevice,
  endSessionOfDevice,
  listKeysOfSession,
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

async function forgetKeys(
  services: AccessServices,
  userId: string,
  keys: readonly string[],
): Promise<void> {
  await disconnectKeys(services, userId, keys);
  await settleAll(keys.map((key) => deleteSignedOutDevice(services.database, { userId, key })));
}

export async function forgetSignedOutBrowsers(services: AccessServices): Promise<void> {
  const browsers = await listSignedOutDevices(services.database);
  await settleAll(browsers.map(({ userId, key }) => forgetKeys(services, userId, [key])));
}

export async function removeAccessOfSession(
  services: AccessServices,
  session: { id: string; userId: string },
): Promise<void> {
  const keys = await listKeysOfSession(services.database, session.id);
  await forgetKeys(services, session.userId, keys);
}

export async function signOutBrowser(
  services: AccessServices,
  browser: OwnedKey,
): Promise<boolean> {
  const sessionId = await endSessionOfDevice(services.database, browser);
  if (sessionId === null) {
    await disconnectKeys(services, browser.userId, [browser.key]);
    return false;
  }
  const keys = await listKeysOfSession(services.database, sessionId);
  await forgetKeys(services, browser.userId, [...new Set([browser.key, ...keys])]);
  return true;
}
