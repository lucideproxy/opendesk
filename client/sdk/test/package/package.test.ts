import { afterAll, beforeAll, expect, setDefaultTimeout, test } from "bun:test";
import { cp, mkdir, mkdtemp, readdir, realpath, rm, symlink } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { $ } from "bun";

const sdk = fileURLToPath(new URL("../../", import.meta.url));
const COMPILER_OPTIONS = {
  target: "ES2023",
  lib: ["ESNext", "DOM", "DOM.Iterable"],
  types: [],
  strict: true,
  exactOptionalPropertyTypes: true,
  skipLibCheck: false,
  outDir: "out",
  rootDir: ".",
};

setDefaultTimeout(60_000);

let app: string;
let installed: string;
const consumers = ["consumer.ts"];

beforeAll(async () => {
  app = await realpath(await mkdtemp(join(tmpdir(), "opendesk-package-")));
  installed = join(app, "node_modules/@opendesk/client");
  await mkdir(installed, { recursive: true });
  await $`bun pm pack --destination ${app}`.cwd(join(sdk, "dist")).quiet();
  const [archive = ""] = (await readdir(app)).filter((name) => name.endsWith(".tgz"));
  await $`tar -xzf ${join(app, archive)} -C ${installed} --strip-components=1`.quiet();
  const { dependencies } = (await Bun.file(join(installed, "package.json")).json()) as {
    dependencies: Record<string, string>;
  };
  for (const name of Object.keys(dependencies)) {
    const root = name === "jose" ? join(sdk, "../../shared/grants") : sdk;
    await symlink(
      await realpath(join(root, "node_modules", name)),
      join(app, "node_modules", name),
    );
  }
  await cp(new URL("consumer.ts", import.meta.url), join(app, "consumer.ts"));
  const guide = await Bun.file(join(sdk, "../../docs/integration-quickstart.md")).text();
  const snippets = [...guide.matchAll(/^```ts\n([\s\S]*?)^```$/gm)];
  expect(snippets).toHaveLength(3);
  for (const [index, match] of snippets.entries()) {
    const source = match[1] ?? "";
    const globals = source.includes('from "@opendesk/client/server"')
      ? "declare const process: { env: Record<string, string | undefined> };\n"
      : "";
    const name = `integration-quickstart-${index + 1}.ts`;
    await Bun.write(join(app, name), globals + source);
    consumers.push(name);
  }
  await Bun.write(join(app, "package.json"), JSON.stringify({ type: "module" }));
});
afterAll(() => rm(app, { recursive: true, force: true }));

test("needs nothing from this repository", async () => {
  const files = (await readdir(installed)).filter((name) => /\.(js|ts)$/.test(name));
  expect(files).toContain("account.d.ts");
  for (const name of files) {
    const text = await Bun.file(join(installed, name)).text();
    expect(text).not.toMatch(/(from|import\()\s*["'](@opendesk\/|react|better-auth)/);
  }
});

for (const [module, moduleResolution] of [
  ["NodeNext", "NodeNext"],
  ["ESNext", "Bundler"],
] as const) {
  test(`type-checks in another project with ${moduleResolution} resolution`, async () => {
    const compilerOptions = { ...COMPILER_OPTIONS, module, moduleResolution };
    await Bun.write(
      join(app, "tsconfig.json"),
      JSON.stringify({ compilerOptions, files: consumers }),
    );
    const tsc = join(sdk, "../../node_modules/.bin/tsc");
    const { exitCode, stdout } = await $`${tsc} -p .`.cwd(app).nothrow().quiet();
    expect(stdout.toString()).toBe("");
    expect(exitCode).toBe(0);
  });
}

test("runs in Node without a bundler", async () => {
  const output = await $`node out/consumer.js`.cwd(app).text();
  expect(output.trim()).toBe("Ada unauthorized function function function function function");
});

test("bundles for a browser", async () => {
  const { success, outputs } = await Bun.build({
    entrypoints: [join(app, "out/consumer.js")],
    target: "browser",
  });
  expect(success).toBe(true);
  expect(await outputs[0]?.text()).not.toContain("require(");
});
