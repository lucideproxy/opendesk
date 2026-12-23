import { execFile } from "node:child_process";
import { cp, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { afterAll, beforeAll, expect, test } from "vitest";
import { workerRoot } from "./worker-config.ts";

const run = promisify(execFile);
const cwd = fileURLToPath(workerRoot);
const ORIGIN = "https://desk.example";

let folder: string;
let config: string;

function wrangler(...parameters: string[]) {
  return run("bun", ["run", "wrangler", "d1", ...parameters, "--local", "--config", config], {
    cwd,
  });
}

function makeLink(...email: string[]) {
  return run("bun", ["run", "reset-password", "--local", "--config", config, ...email], { cwd });
}

beforeAll(async () => {
  folder = await mkdtemp(join(tmpdir(), "dididesk-reset-"));
  config = join(folder, "wrangler.json");
  await cp(new URL("../core/drizzle", workerRoot), join(folder, "drizzle"), { recursive: true });
  const database = { binding: "DB", database_name: "dididesk", migrations_dir: "drizzle" };
  const settings = { name: "dididesk-reset", compatibility_date: "2026-12-17" };
  const vars = { PUBLIC_ORIGIN: ORIGIN };
  await writeFile(config, JSON.stringify({ ...settings, vars, d1_databases: [database] }));
  await wrangler("migrations", "apply", "DB");
  const people =
    "('1', 'Ada', 'ada@example.com', 0, 0), ('2', 'O''Neil', 'o''neil@example.com', 0, 0)";
  const columns = "(id, name, email, created_at, updated_at)";
  await wrangler("execute", "DB", "--command", `INSERT INTO user ${columns} VALUES ${people}`);
});

afterAll(() => rm(folder, { recursive: true }));

test("prints a link for the chosen account and stores only a digest of it", async () => {
  await makeLink("O'Neil@example.com");
  const { stdout } = await makeLink("O'Neil@example.com");
  const token = /^https:\/\/desk\.example\/reset-password#([\w-]{43})$/m.exec(stdout)?.[1];
  expect(token).toBeDefined();
  const saved = await wrangler(
    "execute",
    "DB",
    "--json",
    "--command",
    "SELECT * FROM verification",
  );
  const [{ results }] = JSON.parse(saved.stdout) as [{ results: Record<string, unknown>[] }];
  expect(results).toHaveLength(1);
  expect(results[0]).toMatchObject({ value: "2" });
  expect(saved.stdout).not.toContain(token);
});

test("asks which account to reset when there are several", async () => {
  await expect(makeLink()).rejects.toThrow("there are several accounts");
});
