import { expect, test } from "bun:test";
import { copyFileSync, mkdtempSync, readFileSync, rmSync, statSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { parseEnv } from "node:util";
import { readSettings } from "../src/settings.ts";

function configure() {
  const folder = mkdtempSync(join(tmpdir(), "opendesk-portable-"));
  try {
    const file = join(folder, ".env");
    const script = join(folder, "configure.mjs");
    copyFileSync(join(import.meta.dir, "../portable/configure.mjs"), script);
    function run() {
      const child = Bun.spawnSync([process.execPath, script], { cwd: folder });
      expect(child.exitCode).toBe(0);
      return readFileSync(file, "utf8");
    }
    const first = run();
    expect(statSync(join(folder, "branding")).isDirectory()).toBe(true);
    expect(run() === first).toBe(true);
    if (process.platform !== "win32") expect(statSync(file).mode & 0o077).toBe(0);
    return readSettings(parseEnv(first));
  } finally {
    rmSync(folder, { recursive: true, force: true });
  }
}

test("portable setup creates private per-install settings and preserves them on retry", () => {
  const settings = configure();
  expect(settings.hostname).toBe("127.0.0.1");
  expect(settings.configuration.publicOrigin).toBe("http://127.0.0.1:8080");
  expect(settings.configuration.signup).toBe("first");
  expect(settings.configuration.routes).toEqual(["direct"]);
  expect(settings.configuration.authSecret === configure().configuration.authSecret).toBe(false);
});
