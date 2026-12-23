import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { verifyKeyProof } from "@dididesk/grants";
import { loadProjectKey } from "../src/config.ts";

const SCRIPT = fileURLToPath(new URL("../scripts/generate-project-key.ts", import.meta.url));
const SERVER = "https://desk.example.com";

let folderWithoutDotenv: string;

beforeAll(async () => {
  folderWithoutDotenv = await mkdtemp(join(tmpdir(), "dididesk-key-"));
});

afterAll(async () => {
  await rm(folderWithoutDotenv, { recursive: true, force: true });
});

async function runScript(environment: Record<string, string>) {
  const child = Bun.spawn([process.execPath, SCRIPT], {
    cwd: folderWithoutDotenv,
    env: { PATH: process.env["PATH"] ?? "", ...environment },
    stdout: "pipe",
    stderr: "pipe",
  });
  const [stdout, stderr, exitCode] = await Promise.all([
    new Response(child.stdout).text(),
    new Response(child.stderr).text(),
    child.exited,
  ]);
  return { stdout, stderr, exitCode, proof: stderr.trim().split("\n").at(-1) ?? "" };
}

describe("the key script", () => {
  test("creates a key and proves it to the configured server", async () => {
    const { stdout, proof } = await runScript({ DIDIDESK_URL: `${SERVER}/` });

    const seed = stdout.trim().replace("DIDIDESK_PROJECT_KEY=", "");
    const { publicKey } = await loadProjectKey(seed);
    expect(await verifyKeyProof(proof, SERVER)).toBe(publicKey);
  });

  test("proves an existing key again without replacing it", async () => {
    const seed = "A".repeat(43);

    const { stdout, proof } = await runScript({
      DIDIDESK_URL: SERVER,
      DIDIDESK_PROJECT_KEY: seed,
    });

    expect(stdout).toBe("");
    expect(await verifyKeyProof(proof, SERVER)).toBe((await loadProjectKey(seed)).publicKey);
  });

  test("gives the owner 5 minutes to paste the proof", async () => {
    const { proof } = await runScript({ DIDIDESK_URL: SERVER });

    const fourMinutesLater = new Date(Date.now() + 4 * 60_000);
    const sevenMinutesLater = new Date(Date.now() + 7 * 60_000);
    expect(await verifyKeyProof(proof, SERVER, { now: fourMinutesLater })).not.toBeNull();
    expect(await verifyKeyProof(proof, SERVER, { now: sevenMinutesLater })).toBeNull();
  });

  test("refuses to run without knowing the server", async () => {
    const { exitCode, stdout } = await runScript({});

    expect(exitCode).not.toBe(0);
    expect(stdout).toBe("");
  });
});
