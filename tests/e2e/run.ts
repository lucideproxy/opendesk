import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { parseArgs } from "node:util";
import { repository, suite } from "./lib/build.ts";
import { forgetLeftoverPairings } from "./lib/host.ts";

const SERVERS = ["worker", "selfhost"];
const PROJECTS = ["scenarios", "latency"];

const { values, positionals } = parseArgs({
  args: process.argv.slice(2),
  options: {
    server: { type: "string", default: process.env.DIDIDESK_E2E_SERVER ?? "worker" },
    grep: { type: "string", short: "g" },
    project: { type: "string" },
    output: { type: "string" },
  },
  allowPositionals: true,
});
if (!SERVERS.includes(values.server)) {
  throw new Error(`--server must be one of ${SERVERS.join(", ")}`);
}

const build = await mkdtemp(join(tmpdir(), "dididesk-e2e-build-"));
process.on("SIGINT", () => {});

async function compile(output: string, cwd: string, target: string): Promise<void> {
  const child = Bun.spawn(["go", "build", "-o", join(build, output), target], {
    cwd,
    stdout: "inherit",
    stderr: "inherit",
  });
  if ((await child.exited) !== 0) throw new Error(`go build failed in ${cwd}`);
}

async function buildDashboard(): Promise<void> {
  const child = Bun.spawn(
    ["bunx", "vite", "build", "--outDir", join(build, "dashboard"), "--logLevel", "error"],
    { cwd: join(repository, "client/dashboard"), stdout: "inherit", stderr: "inherit" },
  );
  if ((await child.exited) !== 0) throw new Error("the dashboard did not build");
}

async function bundlePageScripts(): Promise<void> {
  const scripts = {
    "probe.js": "probe/in-page.ts",
    "tap.js": "harness/rtc-tap.ts",
    "viewer.js": "harness/viewer.ts",
  };
  await Promise.all(
    Object.entries(scripts).map(([name, entry]) =>
      Bun.build({
        entrypoints: [join(suite, entry)],
        outdir: join(build, "page"),
        naming: name,
        target: "browser",
        format: "iife",
        throw: true,
      }),
    ),
  );
}

async function playwright(project: string): Promise<number> {
  const filters = [
    ...(values.grep ? ["--grep", values.grep] : []),
    ...(values.output ? ["--output", resolve(values.output, project)] : []),
  ];
  const child = Bun.spawn(
    [
      "bunx",
      "playwright",
      "test",
      `--project=${project}`,
      "--pass-with-no-tests",
      ...filters,
    ].concat(positionals),
    {
      cwd: suite,
      stdio: ["inherit", "inherit", "inherit"],
      env: {
        ...process.env,
        DIDIDESK_E2E_BUILD: build,
        DIDIDESK_E2E_SERVER: values.server,
      },
    },
  );
  return child.exited;
}

let failed = false;
try {
  await Promise.all([
    compile("dididesk-e2e-turn", join(suite, "turn"), "."),
    compile("dididesk-host", join(repository, "host"), "./cmd/dididesk-host"),
    bundlePageScripts(),
    buildDashboard(),
  ]);
  for (const project of values.project ? [values.project] : PROJECTS) {
    const code = await playwright(project);
    failed ||= code !== 0;
    if (code === 130) break;
  }
} finally {
  process.env.DIDIDESK_E2E_BUILD = build;
  await forgetLeftoverPairings();
  await rm(build, { recursive: true, force: true });
}
process.exit(failed ? 1 : 0);
