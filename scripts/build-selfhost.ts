import { cp, mkdir, mkdtemp } from "node:fs/promises";
import { resolve } from "node:path";
import { $ } from "bun";

const root = resolve(import.meta.dir, "..");
const build = resolve(root, "build");
await $`bun run --filter @opendesk/dashboard build`.cwd(root);
await mkdir(build, { recursive: true });
const folder = await mkdtemp(resolve(build, "opendesk-server-"));
const program = resolve(folder, "opendesk.mjs");
await $`bun build server/selfhost/src/index.ts --target=bun --minify --outfile ${program}`.cwd(
  root,
);

const files = {
  "server/selfhost/portable/configure.mjs": "configure.mjs",
  "server/selfhost/portable/README.md": "README.md",
  "docs/self-hosting.md": "self-hosting.md",
  LICENSE: "LICENSE",
  "server/core/drizzle": "migrations",
  "client/dashboard/dist": "dashboard",
};
for (const [source, target] of Object.entries(files)) {
  await cp(resolve(root, source), resolve(folder, target), { recursive: true });
}
await mkdir(resolve(folder, "branding"));
console.log(folder);
