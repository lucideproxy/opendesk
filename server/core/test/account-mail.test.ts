import { afterAll, beforeAll, beforeEach, expect, test } from "bun:test";
import type { Mail } from "../src/mail/mailer.ts";
import { contractEnvironment, type ContractServer } from "./contract/index.ts";
import { ApiClient } from "./contract/support/client.ts";
import { addDevice, pairHost } from "./contract/support/people.ts";
import { openHost, openViewer } from "./contract/support/rooms.ts";
import { startBunServerWith } from "./support/bun-server.ts";

const EMAIL = "ada@example.com";
const PASSWORD = "forgotten-test-password";
const CHOSEN = "chosen-test-password";
const SIGN_IN = "/api/auth/sign-in/email";

let server: ContractServer;
let outbox: Mail[] = [];

beforeAll(async () => {
  server = await startBunServerWith(
    { ...contractEnvironment, SERVER_NAME: "Ada & Co" },
    { mailer: { send: (mail) => outbox.push(mail) } },
  );
});
beforeEach(() => {
  outbox = [];
});
afterAll(() => server.stop());

function tokenFor(page: string, email = EMAIL): string {
  const [mail, ...others] = outbox;
  expect(others).toEqual([]);
  expect(mail?.to).toBe(email);
  const link = new RegExp(`https?://[^/\\s]+/${page}#(\\S+)`);
  const token = link.exec(mail?.text ?? "")?.[1];
  if (!token) throw new Error(`no link to ${page}`);
  expect(mail?.html).toContain(`/${page}#${token}"`);
  return token;
}

test("an account works only after its address is confirmed", async () => {
  const client = new ApiClient(server);
  expect((await client.get("/api/config")).body).toMatchObject({ email: true });
  await client.post("/api/auth/sign-up/email", { name: "Ada", email: EMAIL, password: PASSWORD });
  expect(outbox[0]?.subject).toBe("Confirm your email for Ada & Co");
  expect(outbox[0]?.html).toContain("Ada &amp; Co");
  const token = tokenFor("verify-email");
  expect((await client.get("/api/machines")).status).toBe(401);
  const early = await client.post(SIGN_IN, { email: EMAIL, password: PASSWORD });
  expect(early).toMatchObject({ status: 403, body: { code: "EMAIL_NOT_VERIFIED" } });

  expect((await client.post("/api/auth/verify-email", { token: "a.guessed.token" })).status).toBe(
    401,
  );
  expect((await client.post("/api/auth/verify-email", { token })).status).toBe(200);
  expect((await client.get("/api/machines")).status).toBe(200);
});

test("a reset link arrives by email and strangers learn nothing", async () => {
  const client = new ApiClient(server);
  const ask = (email: string) => client.post("/api/auth/request-password-reset", { email });
  const stranger = await ask("eve@example.com");
  expect(outbox).toEqual([]);
  const known = await ask(EMAIL);
  expect([known.status, known.body]).toEqual([stranger.status, stranger.body]);
  const reset = { token: tokenFor("reset-password"), newPassword: CHOSEN };
  expect((await client.post("/api/auth/reset-password", reset)).status).toBe(200);
  expect((await client.post(SIGN_IN, { email: EMAIL, password: CHOSEN })).status).toBe(200);
});

test("a reset signs every browser out and takes its access away", async () => {
  const email = "cy@example.com";
  const thief = new ApiClient(server);
  await thief.post("/api/auth/sign-up/email", { name: "Cy", email, password: PASSWORD });
  await thief.post("/api/auth/verify-email", { token: tokenFor("verify-email", email) });
  const issuer = await addDevice(thief);
  const machine = await pairHost(server, issuer);
  const { socket: host, ready } = await openHost(server, machine);
  const { socket: viewer } = await openViewer(server, machine, issuer);
  expect(ready.issuers).toEqual([issuer.key.publicKey]);

  outbox = [];
  const owner = new ApiClient(server);
  await owner.post("/api/auth/request-password-reset", { email });
  const body = { token: tokenFor("reset-password", email), newPassword: CHOSEN };
  const reset = await owner.post("/api/auth/reset-password", body);
  expect(reset.status).toBe(200);
  expect((await host.next("server.revoked")).issuer).toBe(issuer.key.publicKey);
  expect(await viewer.closeCode()).toBe(4001);
  expect((await thief.get("/api/machines")).status).toBe(401);
  await host.close();
  expect((await openHost(server, machine)).ready.issuers).toEqual([]);
});

test("a reset confirms the address, because the link reached its owner", async () => {
  const email = "bo@example.com";
  const client = new ApiClient(server);
  await client.post("/api/auth/sign-up/email", { name: "Bo", email, password: PASSWORD });
  outbox = [];
  await client.post("/api/auth/request-password-reset", { email });
  const token = /reset-password#(\S+)/.exec(outbox[0]?.text ?? "")?.[1];
  await client.post("/api/auth/reset-password", { token, newPassword: CHOSEN });
  expect((await client.post(SIGN_IN, { email, password: CHOSEN })).status).toBe(200);
});

test("one address gets only a few emails a minute, whoever asks", async () => {
  const statuses: number[] = [];
  for (let count = 0; count < 5; count += 1) {
    const body = { email: "flooded@example.com" };
    const reply = await new ApiClient(server).post("/api/auth/request-password-reset", body);
    statuses.push(reply.status);
  }
  expect(statuses).toEqual([200, 200, 200, 429, 429]);
});
