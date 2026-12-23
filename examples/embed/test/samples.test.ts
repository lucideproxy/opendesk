import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { generateSigningKey, type SigningKey, verifyGrant } from "@dididesk/grants";
import * as v from "valibot";
import { serve } from "../samples/existing-backend.ts";
import { GrantResponse } from "../src/shared/api.ts";

const ORIGIN = "https://app.example.com";
const MACHINE = "machine-0123456789abcdef";

let projectKey: SigningKey;
let server: ReturnType<typeof serve>;

beforeAll(async () => {
  projectKey = await generateSigningKey();
  server = serve(
    {
      origin: ORIGIN,
      projectKey,
      authenticate: (request) => {
        const userId = request.headers.get("x-user");
        const subscription = request.headers.get("x-subscription") ?? "none";
        return Promise.resolve(userId === null ? null : { userId, subscription });
      },
      isSubscriptionActive: (subscription) => subscription === "active",
      ownsMachine: (userId, machineId) =>
        Promise.resolve(userId === "ada" && machineId === MACHINE),
    },
    0,
  );
});

afterAll(async () => {
  await server.stop(true);
});

function ask(headers: Record<string, string>, viewerKey = "A".repeat(43), machineId = MACHINE) {
  return fetch(new URL(`/api/desktop/${machineId}/grant`, server.url), {
    method: "POST",
    headers: { origin: ORIGIN, "content-type": "application/json", ...headers },
    body: JSON.stringify({ viewerKey }),
  });
}

describe("the endpoint for an existing backend", () => {
  const paying = { "x-user": "ada", "x-subscription": "active" };

  test("signs a grant for a subscriber's own computer", async () => {
    const response = await ask(paying);

    const { grant } = v.parse(GrantResponse, await response.json());
    const claims = await verifyGrant(grant, projectKey.publicKey, MACHINE);
    expect(claims).toMatchObject({ sub: "ada", vk: "A".repeat(43) });
  });

  test("refuses everyone else", async () => {
    const responses = await Promise.all([
      ask({ ...paying, origin: "https://attacker.example" }),
      ask({}),
      ask({ "x-user": "ada", "x-subscription": "lapsed" }),
      ask(paying, "A".repeat(43), "machine-of-someone-else"),
      ask(paying, "short"),
    ]);

    expect(responses.map((response) => response.status)).toEqual([403, 401, 403, 404, 400]);
  });
});
