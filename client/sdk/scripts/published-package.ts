import { copyFile, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import grants from "../../../shared/grants/package.json" with { type: "json" };
import source from "../package.json" with { type: "json" };

const packageRoot = new URL("../", import.meta.url);
const dist = new URL("dist/", packageRoot);

function entryPoint(name: string) {
  return { types: `./${name}.d.ts`, default: `./${name}.js` };
}

export async function writePublishedPackage(): Promise<void> {
  const { name, version, description, license, repository, type, sideEffects } = source;
  const published = {
    name,
    version,
    description,
    license,
    repository,
    type,
    sideEffects,
    dependencies: { jose: grants.dependencies.jose, valibot: source.dependencies.valibot },
    exports: {
      ".": entryPoint("index"),
      "./account": entryPoint("account"),
      "./device": entryPoint("device"),
      "./pairing": entryPoint("pairing"),
      "./server": entryPoint("server"),
    },
  };
  await writeFile(new URL("package.json", dist), `${JSON.stringify(published, null, 2)}\n`);
  await copyFile(fileURLToPath(new URL("README.md", packageRoot)), new URL("README.md", dist));
  await copyFile(fileURLToPath(new URL("../../LICENSE", packageRoot)), new URL("LICENSE", dist));
}
