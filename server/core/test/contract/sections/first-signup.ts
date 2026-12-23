import assert from "node:assert/strict";
import { ServerConfig } from "@dididesk/protocol";
import { ApiClient, expectBody } from "../support/client.ts";
import { PASSWORD, randomEmail } from "../support/people.ts";
import type { Section } from "../support/server.ts";

export const firstSignupSection: Section = ({ describe, test }, server) => {
  describe("with signup for the first account only", () => {
    test("lets exactly one of many simultaneous sign-ups in, then closes", async () => {
      const visitor = new ApiClient(server());
      const signup = async () =>
        expectBody(await visitor.get("/api/config"), 200, ServerConfig).signup;
      assert.equal(await signup(), true);

      const clients = Array.from({ length: 6 }, () => new ApiClient(server()));
      const replies = await Promise.all(
        clients.map((client) => {
          const account = { name: "Ada", email: randomEmail(), password: PASSWORD };
          return client.post("/api/auth/sign-up/email", account);
        }),
      );
      const accepted = replies.filter(({ status }) => status === 200);
      assert.equal(accepted.length, 1, JSON.stringify(replies.map(({ status }) => status)));
      const lists = await Promise.all(clients.map((client) => client.get("/api/machines")));
      assert.equal(lists.filter(({ status }) => status === 200).length, 1);

      assert.equal(await signup(), false);
      const late = { name: "Bob", email: randomEmail(), password: PASSWORD };
      assert.equal((await visitor.post("/api/auth/sign-up/email", late)).status, 403);
    });
  });
};
