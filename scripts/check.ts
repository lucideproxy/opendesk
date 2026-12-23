import { resolve } from "node:path";
import {
  actionlint,
  clangFormat,
  goModules,
  golangciLint,
  nativeSources,
  projectFiles,
  shellcheck,
} from "./tools.ts";

type Task = {
  id: string;
  command: string[];
  cwd?: string;
  env?: Record<string, string>;
  failOnOutput?: boolean;
};

const HOST = "host";
const RELAY = "tests/e2e/turn";

function goLint(id: string, cwd: string): Task {
  const config = resolve(".golangci.yml");
  const command = [...golangciLint, "run", "--allow-parallel-runners", "--config", config, "./..."];
  return { id, command, cwd };
}

function crossVet(target: "linux" | "windows"): Task {
  return {
    id: `vet:${target}`,
    command: ["go", "vet", "./..."],
    cwd: HOST,
    env: { GOOS: target, CGO_ENABLED: "0" },
  };
}

const sources = await nativeSources();
const scripts = await projectFiles("*.sh");

const tasks: Task[] = [
  { id: "format:prettier", command: ["bun", "run", "prettier", "--check", "."] },
  { id: "format:gofmt", command: ["gofmt", "-l", ...(await goModules())], failOnOutput: true },
  ...(clangFormat && sources.length > 0
    ? [{ id: "format:clang", command: [...clangFormat, "--dry-run", "-Werror", ...sources] }]
    : []),
  { id: "comments", command: ["bun", "scripts/no-comments.ts"] },
  { id: "lint:typescript", command: ["bun", "run", "oxlint"] },
  goLint("lint:go", HOST),
  goLint("lint:relay", RELAY),
  ...(scripts.length > 0 ? [{ id: "lint:shell", command: [...shellcheck, ...scripts] }] : []),
  { id: "lint:actions", command: actionlint },
  { id: "typecheck", command: ["bun", "run", "typecheck"] },
  { id: "test:unit", command: ["bun", "run", "--filter", "!@dididesk/worker", "test"] },
  { id: "test:brand", command: ["bun", "test", "./brand"] },
  { id: "test:worker", command: ["bun", "run", "--filter", "@dididesk/worker", "test"] },
  { id: "test:go", command: ["go", "test", "./..."], cwd: HOST },
  { id: "test:browser", command: ["bun", "run", "--filter", "@dididesk/client", "test:browser"] },
  { id: "build:dashboard", command: ["bun", "run", "--filter", "@dididesk/dashboard", "build"] },
  { id: "build:sdk", command: ["bun", "run", "--filter", "@dididesk/client", "build"] },
  {
    id: "build:site",
    command: ["bun", "run", "--filter", "@dididesk/site", "build"],
    env: { DIDIDESK_SITE_DOMAIN: "opendesk.example" },
  },
  { id: "vet:host", command: ["go", "vet", "./..."], cwd: HOST },
  crossVet("linux"),
  crossVet("windows"),
];

function matches(task: Task, selector: string): boolean {
  return task.id === selector || task.id.startsWith(`${selector}:`);
}

async function run(task: Task) {
  const started = performance.now();
  const child = Bun.spawn(task.command, {
    cwd: task.cwd ?? ".",
    env: { ...process.env, ...task.env },
    stdout: "pipe",
    stderr: "pipe",
  });
  const [output, errors, code] = await Promise.all([
    new Response(child.stdout).text(),
    new Response(child.stderr).text(),
    child.exited,
  ]);
  const passed = code === 0 && !(task.failOnOutput && output.trim() !== "");
  const seconds = ((performance.now() - started) / 1000).toFixed(1);
  console.log(`${passed ? "pass" : "FAIL"}  ${task.id} (${seconds}s)`);
  return { id: task.id, passed, output: `${output}${errors}` };
}

const selectors = Bun.argv.slice(2);
const unknown = selectors.filter((selector) => !tasks.some((task) => matches(task, selector)));
if (unknown.length > 0) {
  console.error(`unknown task: ${unknown.join(", ")}`);
  console.error(`tasks: ${tasks.map((task) => task.id).join(" ")}`);
  process.exit(1);
}

const selected =
  selectors.length === 0
    ? tasks
    : tasks.filter((task) => selectors.some((selector) => matches(task, selector)));
const results = await Promise.all(selected.map(run));
const failed = results.filter((result) => !result.passed);
for (const { id, output } of failed) console.error(`\n--- ${id}\n${output.trim()}`);
process.exit(failed.length === 0 ? 0 : 1);
