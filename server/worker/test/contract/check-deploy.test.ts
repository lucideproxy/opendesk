import { execFile } from "node:child_process";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { afterAll, beforeAll, expect, test } from "vitest";
import { workerRoot } from "./worker-config.ts";

const run = promisify(execFile);
const cwd = fileURLToPath(workerRoot);

let folder: string;

beforeAll(async () => {
  folder = await mkdtemp(join(tmpdir(), "opendesk-deploy-"));
});
afterAll(() => rm(folder, { recursive: true }));

async function check(vars: Record<string, string>) {
  const config = join(folder, "wrangler.json");
  const settings = { name: "opendesk-deploy", compatibility_date: "2026-12-17" };
  await writeFile(config, JSON.stringify({ ...settings, vars }));
  return run("bun", ["scripts/check-deploy.ts", "--config", config], { cwd });
}

test("a deploy without a public address is refused", async () => {
  await expect(check({ PUBLIC_ORIGIN: "" })).rejects.toThrow("PUBLIC_ORIGIN is not set");
  await expect(check({})).rejects.toThrow("PUBLIC_ORIGIN is not set");
  await check({ PUBLIC_ORIGIN: "https://desk.example" });
});
