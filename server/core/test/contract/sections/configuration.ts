import assert from "node:assert/strict";
import { ServerConfig } from "@opendesk/protocol";
import { ApiClient, expectBody, expectError } from "../support/client.ts";
import type { Section } from "../support/server.ts";

export const configurationSection: Section = ({ describe, test }, server) => {
  describe("configuration and headers", () => {
    test("reports health and leaves out routes that are not configured", async () => {
      const client = new ApiClient(server());
      assert.equal((await client.get("/api/health")).status, 200);
      assert.deepEqual(expectBody(await client.get("/api/config"), 200, ServerConfig), {
        name: "Contract Desk",
        routes: ["coturn", "direct"],
        signup: true,
        email: false,
        branding: {
          accent: null,
          logo: null,
          helpUrl: null,
          downloads: { mac: null, windows: null },
        },
      });
    });

    test("answers 404 for pictures it was not given", async () => {
      const client = new ApiClient(server());
      for (const path of ["/branding/logo", "/branding/favicon", "/branding/other"]) {
        expectError(await client.get(path), 404, "not-found");
      }
    });

    test("answers unknown endpoints with an api error", async () => {
      expectError(await new ApiClient(server()).get("/api/nothing"), 404, "not-found");
    });

    test("never allows cross-origin reads", async () => {
      const client = new ApiClient(server(), { origin: "https://evil.example" });
      const preflight = await client.request("OPTIONS", "/api/machines", {
        headers: { "access-control-request-method": "GET" },
      });
      for (const reply of [preflight, await client.get("/api/config")]) {
        assert.equal(reply.headers.get("access-control-allow-origin"), null);
        assert.equal(reply.headers.get("access-control-allow-credentials"), null);
      }
    });

    test("serves the dashboard with a fallback and strict headers", async () => {
      const client = new ApiClient(server());
      for (const path of ["/", "/machines/some-machine"]) {
        const { status, headers, body } = await client.get(path);
        assert.equal(status, 200, path);
        assert.match(String(body), /<!doctype html>/i);
        const policy = headers.get("content-security-policy") ?? "";
        assert.match(policy, /default-src 'none'/);
        assert.match(policy, /script-src 'self'(;|$)/);
        assert.match(policy, /style-src 'self'(;|$)/);
        assert.match(policy, /img-src 'self' data: blob:(;|$)/);
        assert.match(policy, /frame-ancestors 'none'/);
        assert.match(policy, /connect-src 'self' wss:\/\/opendesk\.example(;|$)/);
        assert.doesNotMatch(policy, /unsafe/);
        assert.match(headers.get("strict-transport-security") ?? "", /max-age=\d{8}/);
        assert.equal(headers.get("x-content-type-options"), "nosniff");
        assert.equal(headers.get("referrer-policy"), "same-origin");
      }
    });

    test("keeps api replies out of caches", async () => {
      const { headers } = await new ApiClient(server()).get("/api/config");
      assert.equal(headers.get("cache-control"), "no-store");
      assert.equal(headers.get("x-content-type-options"), "nosniff");
    });
  });
};
