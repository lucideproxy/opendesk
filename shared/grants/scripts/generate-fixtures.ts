import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { buildGamepadFixtures } from "./fixtures/gamepad.ts";
import { buildControlFixtures, buildSignalingFixtures } from "./fixtures/messages.ts";
import { buildPointerFixtures, buildTimingFixtures } from "./fixtures/packets.ts";
import {
  buildDescriptionFixtures,
  buildFingerprintFixtures,
  buildPairingFixtures,
} from "./fixtures/proofs.ts";
import { buildTokenFixtures } from "./fixtures/tokens.ts";

const directory = join(import.meta.dir, "../../fixtures");

export async function buildFixtures(): Promise<Record<string, unknown>> {
  return {
    "control.json": buildControlFixtures(),
    "descriptions.json": await buildDescriptionFixtures(),
    "fingerprints.json": await buildFingerprintFixtures(),
    "gamepad.json": buildGamepadFixtures(),
    "pairing.json": await buildPairingFixtures(),
    "pointer.json": buildPointerFixtures(),
    "signaling.json": await buildSignalingFixtures(),
    "timing.json": buildTimingFixtures(),
    "tokens.json": await buildTokenFixtures(),
  };
}

export function readFixture(name: string): Promise<string> {
  return readFile(join(directory, name), "utf8");
}

export function serializeFixture(value: unknown): string {
  return `${JSON.stringify(value, null, 2)}\n`;
}

if (import.meta.main) {
  await mkdir(directory, { recursive: true });
  const fixtures = await buildFixtures();
  await Promise.all(
    Object.entries(fixtures).map(([name, value]) =>
      writeFile(join(directory, name), serializeFixture(value)),
    ),
  );
  console.log(`wrote ${Object.keys(fixtures).length} fixtures`);
}
