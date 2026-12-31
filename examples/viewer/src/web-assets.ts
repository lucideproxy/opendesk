import { fileURLToPath } from "node:url";

export type WebAssets = Map<string, Blob>;

function webFile(name: string): string {
  return fileURLToPath(new URL(`web/${name}`, import.meta.url));
}

export async function buildWebAssets(serverOrigin: string): Promise<WebAssets> {
  const { outputs } = await Bun.build({
    entrypoints: [webFile("main.ts")],
    target: "browser",
    minify: true,
    define: { "process.env.OPENDESK_URL": JSON.stringify(serverOrigin) },
  });
  const [script] = outputs;
  if (!script) throw new Error("the page did not build");
  return new Map<string, Blob>([
    ["index.html", Bun.file(webFile("index.html"))],
    ["main.js", script],
    ["styles.css", Bun.file(webFile("styles.css"))],
  ]);
}
