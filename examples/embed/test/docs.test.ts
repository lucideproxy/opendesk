import { describe, expect, test } from "bun:test";
import { fileURLToPath } from "node:url";

const repository = fileURLToPath(new URL("../../../", import.meta.url));
const examples = fileURLToPath(new URL("../../", import.meta.url));
const DOCUMENTS = ["README.md", "SECURITY.md", "CONTRIBUTING.md", "docs/embedding.md"];
const FENCE = /^```(?:ts|tsx|typescript)\n([\s\S]*?)^```$/gm;

function unindented(code: string): string {
  return code
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .join("\n");
}

async function compiledSources(): Promise<string[]> {
  const glob = new Bun.Glob("*/{src,samples,scripts}/**/*.{ts,tsx}");
  const files = await Array.fromAsync(glob.scan({ cwd: examples }));
  return Promise.all(
    files.map(async (file) => unindented(await Bun.file(`${examples}${file}`).text())),
  );
}

async function samplesIn(document: string): Promise<string[]> {
  const text = await Bun.file(`${repository}${document}`).text();
  return Array.from(text.matchAll(FENCE), (match) => match[1] ?? "");
}

describe("TypeScript in the docs", () => {
  test("is copied from code that the examples type-check", async () => {
    const sources = await compiledSources();
    const samples = await Promise.all(DOCUMENTS.map(samplesIn));

    const strays = samples
      .flat()
      .filter((sample) => !sources.some((source) => source.includes(unindented(sample))));

    expect(samples.flat().length).toBeGreaterThan(5);
    expect(strays).toEqual([]);
  });
});
