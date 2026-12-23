import { claimPairing, type PairedMachine, signProjectToken } from "@dididesk/client/server";
import type { Config } from "../config.ts";

const REQUEST_TIMEOUT_MS = 10_000;

async function authorize({ projectKey, didiDeskOrigin }: Config, userId: string): Promise<string> {
  const token = await signProjectToken(projectKey, { aud: didiDeskOrigin, sub: userId });
  return `Bearer ${token}`;
}

export async function pairMachine(
  config: Config,
  userId: string,
  code: string,
): Promise<PairedMachine> {
  return claimPairing({
    serverUrl: config.didiDeskOrigin,
    code,
    issuer: { key: config.projectKey.publicKey, kind: "project" },
    authorization: await authorize(config, userId),
  });
}

async function deleteAsProject(config: Config, userId: string, path: string): Promise<void> {
  const response = await fetch(new URL(path, config.didiDeskOrigin), {
    method: "DELETE",
    headers: { authorization: await authorize(config, userId) },
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  if (!response.ok && response.status !== 404) {
    throw new Error(`Dididesk answered DELETE ${path} with status ${response.status}`);
  }
}

export function unpairMachine(config: Config, userId: string, machineId: string): Promise<void> {
  return deleteAsProject(config, userId, `/api/machines/${machineId}`);
}

export function endSessions(config: Config, userId: string, machineId: string): Promise<void> {
  return deleteAsProject(config, userId, `/api/machines/${machineId}/sessions`);
}
