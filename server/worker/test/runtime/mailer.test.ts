import { env } from "cloudflare:workers";
import { schema } from "@dididesk/server";
import { beforeAll, expect, test } from "vitest";
import worker from "../../src/index.ts";
import { database, incoming, migrateDatabase } from "./registry.ts";

beforeAll(migrateDatabase);

async function askForReset(send: SendEmail["send"]): Promise<number> {
  const request = incoming("https://opendesk.example/api/auth/request-password-reset", {
    method: "POST",
    headers: { origin: "https://opendesk.example", "content-type": "application/json" },
    body: JSON.stringify({ email: "ada@example.com" }),
  });
  const bindings = { ...env, EMAIL: { send }, EMAIL_FROM: "desk@opendesk.example" };
  const response = await worker.fetch(request, bindings);
  await response.text();
  return response.status;
}

test("mail goes through the binding, and a failed send stays out of the answer", async () => {
  const now = new Date();
  const account = { id: "mail-test", name: "Ada", email: "ada@example.com" };
  await database.insert(schema.user).values({ ...account, createdAt: now, updatedAt: now });
  const sent: unknown[] = [];
  const status = await askForReset((message) => {
    sent.push(message);
    return Promise.resolve({ messageId: "1" });
  });
  expect(status).toBe(200);
  expect(sent).toMatchObject([
    { to: "ada@example.com", from: { email: "desk@opendesk.example", name: "Dididesk" } },
  ]);
  expect(await askForReset(() => Promise.reject(new Error("over the daily limit")))).toBe(200);
});
