import assert from "node:assert/strict";
import { generateSigningKey } from "@opendesk/grants";
import { Machine } from "@opendesk/protocol";
import * as v from "valibot";
import { ApiClient, expectBody, expectError } from "../support/client.ts";
import { PASSWORD, proofOf, randomEmail, signUp } from "../support/people.ts";
import type { ContractServer, Section } from "../support/server.ts";

const SIGN_IN = "/api/auth/sign-in/email";
const SIGN_UP = "/api/auth/sign-up/email";

async function signInAnywhere(server: ContractServer, email: string): Promise<number> {
  const attempt = { email, password: PASSWORD };
  return (await new ApiClient(server).post(SIGN_IN, attempt)).status;
}

function currentMinute(): number {
  return Math.floor(Date.now() / 60_000);
}

export const accountSection: Section = ({ describe, test }, server) => {
  describe("accounts", () => {
    test("signs up, signs out and signs in again", async () => {
      const email = randomEmail();
      const client = new ApiClient(server());
      const created = await client.post(SIGN_UP, { name: "Ada", email, password: PASSWORD });
      assert.equal(created.status, 200, JSON.stringify(created.body));
      expectBody(await client.get("/api/machines"), 200, v.array(Machine));

      assert.equal((await client.post("/api/auth/sign-out", {})).status, 200);
      expectError(await client.get("/api/machines"), 401, "unauthorized");

      const wrong = await client.post(SIGN_IN, { email, password: `${PASSWORD}!` });
      assert.equal(wrong.status, 401);
      assert.equal((await client.post(SIGN_IN, { email, password: PASSWORD })).status, 200);
      expectBody(await client.get("/api/machines"), 200, v.array(Machine));
    });

    test("marks the session cookie as secure, http only and same site", async () => {
      const account = { name: "Ada", email: randomEmail(), password: PASSWORD };
      const { headers } = await new ApiClient(server()).post(SIGN_UP, account);
      const [cookie = ""] = headers.getSetCookie();
      assert.match(cookie, /^__Secure-/);
      for (const attribute of [/; HttpOnly/i, /; Secure/i, /; SameSite=Strict/i]) {
        assert.match(cookie, attribute);
      }
    });

    test("refuses cookie writes from another origin or without one", async () => {
      const client = await signUp(server());
      const proof = await proofOf(await generateSigningKey());
      for (const origin of ["https://evil.example", "null", ""]) {
        const body = { proof, label: "Laptop" };
        const reply = await client.request("POST", "/api/devices", { body, headers: { origin } });
        expectError(reply, 403, "forbidden");
      }
      assert.deepEqual((await client.get("/api/devices")).body, []);
    });

    test("refuses sign-in from another origin", async () => {
      const client = new ApiClient(server(), { origin: "https://evil.example" });
      const reply = await client.post(SIGN_IN, { email: randomEmail(), password: PASSWORD });
      expectError(reply, 403, "forbidden");
    });

    test("limits sign-in attempts for one email from many addresses", async () => {
      let startedIn: number;
      let next: number;
      do {
        startedIn = currentMinute();
        const email = randomEmail();
        const attempts = Array.from({ length: 70 }, () => signInAnywhere(server(), email));
        const statuses = new Set(await Promise.all(attempts));
        assert.deepEqual(statuses, new Set([401, 429]));
        next = await signInAnywhere(server(), email.toUpperCase());
      } while (next !== 429 && currentMinute() !== startedIn);
      assert.equal(next, 429);
      assert.equal(await signInAnywhere(server(), randomEmail()), 401);
    });

    test("needs a readable email address to sign in", async () => {
      const email = randomEmail();
      const client = new ApiClient(server());
      const form = new URLSearchParams({ email, password: PASSWORD }).toString();
      const headers = { "content-type": "application/x-www-form-urlencoded" };
      expectError(await client.send("POST", SIGN_IN, form, headers), 400, "bad-request");
      const listed = { email: [email], password: PASSWORD };
      expectError(await client.post(SIGN_IN, listed), 400, "bad-request");
    });

    test("needs a password of at least 10 characters", async () => {
      const account = { name: "Ada", email: randomEmail(), password: "123456789" };
      assert.equal((await new ApiClient(server()).post(SIGN_UP, account)).status, 400);
    });

    test("only answers the account requests it needs", async () => {
      const client = await signUp(server());
      const outside = "callbackURL=https://evil.example/";
      for (const path of [
        `verify-email?token=guessed&${outside}`,
        `reset-password/guessed?${outside}`,
        `delete-user/callback?token=guessed&${outside}`,
        "list-sessions",
        "error",
      ]) {
        expectError(await client.get(`/api/auth/${path}`), 404, "not-found");
      }
      const attempt = { password: PASSWORD };
      const reply = await client.post("/api/auth/verify-password", attempt);
      expectError(reply, 404, "not-found");
    });

    test("resets a password only with a link made on the server", async () => {
      const client = new ApiClient(server());
      const asked = await client.post("/api/auth/request-password-reset", { email: randomEmail() });
      assert.equal(asked.status, 404);
      const guess = { token: "guessed", newPassword: PASSWORD };
      const statuses: number[] = [];
      for (let count = 0; count < 25 && !statuses.includes(429); count += 1) {
        statuses.push((await client.post("/api/auth/reset-password", guess)).status);
      }
      assert.deepEqual(new Set(statuses), new Set([400, 429]));
    });

    test("limits sign-in attempts from one address", async () => {
      const client = new ApiClient(server());
      const attempt = { email: randomEmail(), password: PASSWORD };
      const statuses: number[] = [];
      for (let count = 0; count < 25 && !statuses.includes(429); count += 1) {
        const reply = await client.post(SIGN_IN, attempt);
        statuses.push(reply.status);
        if (reply.status === 429) expectError(reply, 429, "rate-limited");
      }
      assert.equal(statuses[0], 401);
      assert.equal(statuses.at(-1), 429);
      const other = await new ApiClient(server()).post(SIGN_IN, attempt);
      assert.equal(other.status, 401);
    });
  });
};
