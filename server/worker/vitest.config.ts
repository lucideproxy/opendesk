import { fileURLToPath } from "node:url";
import { cloudflareTest, readD1Migrations } from "@cloudflare/vitest-plugin";
import { defineConfig } from "vitest/config";

const migrations = fileURLToPath(new URL("../core/drizzle", import.meta.url));
const dashboard = fileURLToPath(new URL("../core/test/contract/dashboard", import.meta.url));

export default defineConfig({
  test: {
    projects: [
      {
        plugins: [
          cloudflareTest(async () => ({
            wrangler: { configPath: "./wrangler.jsonc" },
            miniflare: {
              assets: { directory: dashboard, binding: "ASSETS" },
              bindings: {
                PUBLIC_ORIGIN: "https://opendesk.example",
                AUTH_SECRET: "runtime-auth-secret-0123456789abcdef",
                TURN_KEY_ID: "",
                TURN_KEY_API_TOKEN: "",
                COTURN_URLS: "turn:turn.example:3478",
                COTURN_SECRET: "runtime-coturn-secret",
                RELAY_MINUTES_PER_MONTH: "15",
                SECURITY_EVENTS: "ip",
                TEST_MIGRATIONS: await readD1Migrations(migrations),
              },
            },
          })),
        ],
        test: { name: "runtime", include: ["test/runtime/**/*.test.ts"] },
      },
      {
        test: {
          name: "contract",
          include: ["test/contract/**/*.test.ts"],
          testTimeout: 30_000,
          hookTimeout: 60_000,
        },
      },
    ],
  },
});
