import { afterAll, beforeAll, expect, test } from "bun:test";
import { session } from "../src/database/schema.ts";
import { contractEnvironment, type ContractServer } from "./contract/index.ts";
import { signUp } from "./contract/support/people.ts";
import { startBunServerWith } from "./support/bun-server.ts";
import { createTestDatabase } from "./support/database.ts";

const DAY_MS = 86_400_000;
const database = createTestDatabase();
let server: ContractServer;

beforeAll(async () => {
  server = await startBunServerWith(contractEnvironment, { database });
});
afterAll(() => server.stop());

test("whichever request renews the sign-in also renews the cookie", async () => {
  const client = await signUp(server);
  const requests = [
    ["GET", "/api/machines", 200],
    ["GET", "/api/devices", 200],
    ["DELETE", "/api/machines/unknown", 404],
    ["GET", "/api/auth/get-session", 200],
  ] as const;
  for (const [method, path, status] of requests) {
    await database.update(session).set({ expiresAt: new Date(Date.now() + 4 * DAY_MS) });
    const renewed = await client.request(method, path);
    expect(renewed.status).toBe(status);
    expect(renewed.headers.getSetCookie()).toEqual([
      expect.stringMatching(/^__Secure-.+; Max-Age=604800;/) as string,
    ]);
    const again = await client.request(method, path);
    expect(again.headers.getSetCookie()).toEqual([]);
  }
});
