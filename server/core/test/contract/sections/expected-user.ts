import assert from "node:assert/strict";
import { generateSigningKey } from "@opendesk/grants";
import { Device, Machine, Project } from "@opendesk/protocol";
import * as v from "valibot";
import { EXPECTED_USER_HEADER } from "../../../src/http/authentication.ts";
import { ApiClient, expectBody, expectError } from "../support/client.ts";
import {
  addProject,
  createDeviceUser,
  pairHost,
  projectClient,
  proofOf,
  signUp,
} from "../support/people.ts";
import { PUBLIC_ORIGIN, type Section } from "../support/server.ts";

const SIGN_OUT = "/api/auth/sign-out";
const SignedIn = v.object({ user: v.object({ id: v.string() }) });

async function userIdOf(client: ApiClient): Promise<string> {
  return expectBody(await client.get("/api/auth/get-session"), 200, SignedIn).user.id;
}

const expecting = (userId: string) => ({ [EXPECTED_USER_HEADER]: userId });

export const expectedUserSection: Section = ({ describe, test }, server) => {
  describe("requests bound to an expected user", () => {
    test("neither lists nor changes the machines of another signed-in user", async () => {
      const owner = await createDeviceUser(server());
      const { machineId } = await pairHost(server(), owner);
      const other = await userIdOf(await signUp(server()));
      const path = `/api/machines/${machineId}`;
      for (const expected of [other, ""]) {
        const headers = expecting(expected);
        for (const [method, target, body] of [
          ["GET", "/api/machines", undefined],
          ["PATCH", path, { name: "Taken" }],
          ["DELETE", `${path}/sessions`, undefined],
          ["DELETE", path, undefined],
          ["GET", "/api/usage", undefined],
          ["POST", "/api/auth/change-password", {}],
          ["GET", "/api/devices", undefined],
        ] as const) {
          const reply = await owner.client.request(method, target, { headers, body });
          expectError(reply, 401, "unauthorized");
        }
      }
      const headers = expecting(await userIdOf(owner.client));
      const listed = await owner.client.get("/api/machines", { headers });
      const machines = expectBody(listed, 200, v.array(Machine));
      assert.deepEqual(
        machines.map(({ id, name }) => [id, name]),
        [[machineId, "Studio Mac"]],
      );
      assert.equal((await owner.client.request("DELETE", path, { headers })).status, 204);
    });

    test("registers a project only for the expected user", async () => {
      const client = await signUp(server());
      const other = await userIdOf(await signUp(server()));
      const body = { proof: await proofOf(await generateSigningKey()), name: "Embed" };
      const refused = await client.request("POST", "/api/projects", {
        body,
        headers: expecting(other),
      });
      expectError(refused, 401, "unauthorized");
      assert.deepEqual((await client.get("/api/projects")).body, []);
      const headers = expecting(await userIdOf(client));
      expectBody(await client.request("POST", "/api/projects", { body, headers }), 201, Project);
    });

    test("does not sign another user out", async () => {
      const { client, key } = await createDeviceUser(server());
      const other = await userIdOf(await signUp(server()));
      const userId = await userIdOf(client);
      const refused = await client.request("POST", SIGN_OUT, {
        body: {},
        headers: expecting(other),
      });
      expectError(refused, 401, "unauthorized");
      assert.deepEqual(refused.headers.getSetCookie(), []);
      const devices = expectBody(await client.get("/api/devices"), 200, v.array(Device));
      assert.deepEqual(
        devices.map((device) => device.key),
        [key.publicKey],
      );
      const headers = expecting(userId);
      assert.equal((await client.request("POST", SIGN_OUT, { body: {}, headers })).status, 200);
      expectError(await client.get("/api/devices"), 401, "unauthorized");
    });

    test("signs out the same way with or without the header when nobody is signed in", async () => {
      const client = new ApiClient(server());
      const unbound = await client.post(SIGN_OUT, {});
      const headers = expecting("signed-out-user");
      const bound = await client.request("POST", SIGN_OUT, { body: {}, headers });
      assert.equal(bound.status, 200);
      assert.deepEqual([bound.status, bound.body], [unbound.status, unbound.body]);
    });

    test("still refuses a sign-out from another origin", async () => {
      const client = await signUp(server());
      const headers = { ...expecting(await userIdOf(client)), origin: "https://evil.example" };
      const reply = await client.request("POST", SIGN_OUT, { body: {}, headers });
      expectError(reply, 403, "forbidden");
      assert.equal((await client.get("/api/devices")).status, 200);
    });

    test("never takes a project token for the expected user", async () => {
      const owner = await signUp(server());
      const key = await addProject(owner);
      const { client } = await projectClient(server(), key, "customer-1", PUBLIC_ORIGIN);
      assert.equal((await client.get("/api/machines")).status, 200);
      for (const expected of [await userIdOf(owner), "customer-1"]) {
        const reply = await client.get("/api/machines", { headers: expecting(expected) });
        expectError(reply, 401, "unauthorized");
      }
    });
  });
};
