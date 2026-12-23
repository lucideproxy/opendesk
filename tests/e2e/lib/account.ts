import { randomBytes } from "node:crypto";
import { expect, type Page } from "@playwright/test";

export type Account = { email: string; password: string; userId: string };

export function newCredentials() {
  const id = randomBytes(9).toString("hex");
  return { email: `e2e-${id}@dididesk.test`, password: randomBytes(18).toString("base64url") };
}

async function post(page: Page, origin: string, path: string, data: object) {
  const response = await page.request.post(`${origin}${path}`, { headers: { origin }, data });
  expect(response.ok(), `POST ${path} answered ${response.status()} ${await response.text()}`).toBe(
    true,
  );
  return (await response.json()) as unknown;
}

export async function signUp(page: Page, origin: string): Promise<Account> {
  const credentials = newCredentials();
  const data = { name: "End to end", ...credentials };
  const signedUp = await post(page, origin, "/api/auth/sign-up/email", data);
  const { user } = signedUp as { user: { id: string } };
  return { ...credentials, userId: user.id };
}

export async function signIn(page: Page, origin: string, account: Account): Promise<void> {
  const { email, password } = account;
  await post(page, origin, "/api/auth/sign-in/email", { email, password });
}

export async function disconnectSessions(page: Page, origin: string, machineId: string) {
  const path = `/api/machines/${machineId}/sessions`;
  const response = await page.request.delete(`${origin}${path}`, { headers: { origin } });
  expect(response.status(), `DELETE ${path}`).toBe(204);
}

export async function removeDevice(page: Page, origin: string, key: string): Promise<void> {
  const path = `/api/devices/${key}`;
  const response = await page.request.delete(`${origin}${path}`, { headers: { origin } });
  expect(response.status(), `DELETE ${path}`).toBe(204);
}

export async function onlineMachines(page: Page, origin: string): Promise<string[]> {
  const response = await page.request.get(`${origin}/api/machines`);
  expect(response.status(), "GET /api/machines").toBe(200);
  const machines = (await response.json()) as { id: string; online: boolean }[];
  return machines.filter((machine) => machine.online).map((machine) => machine.id);
}

export async function registerDevice(page: Page, origin: string, proof: string): Promise<void> {
  await post(page, origin, "/api/devices", { proof, label: "End to end browser" });
}
