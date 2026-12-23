import assert from "node:assert/strict";
import { ServerConfig } from "@dididesk/protocol";
import { ApiClient, expectBody } from "../support/client.ts";
import { PASSWORD, randomEmail } from "../support/people.ts";
import type { Section } from "../support/server.ts";

export const closedSignupSection: Section = ({ describe, test }, server) => {
  describe("with signup turned off", () => {
    test("announces it and refuses new accounts", async () => {
      const client = new ApiClient(server());
      assert.equal(expectBody(await client.get("/api/config"), 200, ServerConfig).signup, false);
      const account = { name: "Ada", email: randomEmail(), password: PASSWORD };
      const reply = await client.post("/api/auth/sign-up/email", account);
      assert.ok(reply.status >= 400 && reply.status < 500, String(reply.status));
      assert.equal(reply.headers.getSetCookie().length, 0);
    });
  });
};
