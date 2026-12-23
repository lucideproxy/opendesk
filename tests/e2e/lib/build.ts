import { join } from "node:path";
import { fileURLToPath } from "node:url";

export const repository = fileURLToPath(new URL("../../../", import.meta.url));
export const suite = join(repository, "tests/e2e");

export type Artifacts = {
  turn: string;
  host: string;
  hosts: string;
  pageScripts: string;
  dashboard: string;
};

export function artifacts(): Artifacts {
  const directory = process.env.DIDIDESK_E2E_BUILD;
  if (!directory)
    throw new Error("DIDIDESK_E2E_BUILD is not set; run the suite with `bun run e2e`");
  return {
    turn: join(directory, "dididesk-e2e-turn"),
    host: join(directory, "dididesk-host"),
    hosts: join(directory, "hosts"),
    pageScripts: join(directory, "page"),
    dashboard: join(directory, "dashboard"),
  };
}
