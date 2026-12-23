import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { type BrowserContext, expect, type Page } from "@playwright/test";
import type { SessionState } from "@dididesk/client";
import { artifacts, suite } from "./build.ts";

const PAGE_PATH = "/e2e-viewer/";

export async function instrument(context: BrowserContext, origin: string): Promise<void> {
  const scripts = artifacts().pageScripts;
  await context.grantPermissions(["camera", "microphone", "local-network-access"], { origin });
  await context.addInitScript({ path: join(scripts, "tap.js") });
  await context.addInitScript({ path: join(scripts, "probe.js") });
}

export async function openViewerPage(page: Page, origin: string): Promise<void> {
  const html = await readFile(join(suite, "harness/page.html"), "utf8");
  const script = await readFile(join(artifacts().pageScripts, "viewer.js"), "utf8");
  await page.route(`${origin}${PAGE_PATH}`, (route) =>
    route.fulfill({ contentType: "text/html", body: html }),
  );
  await page.route(`${origin}${PAGE_PATH}viewer.js`, (route) =>
    route.fulfill({ contentType: "text/javascript", body: script }),
  );
  await page.goto(`${origin}${PAGE_PATH}`);
}

export function viewerLog(page: Page) {
  return page.evaluate(() => window.didideskViewer.log());
}

export async function latestState(page: Page): Promise<SessionState | undefined> {
  return (await viewerLog(page)).states.at(-1);
}

export async function expectStatus(
  page: Page,
  status: SessionState["status"],
  timeout = 10_000,
): Promise<SessionState> {
  await expect.poll(async () => (await latestState(page))?.status, { timeout }).toBe(status);
  return (await latestState(page)) as SessionState;
}

export async function expectReconnecting(page: Page, timeout = 20_000): Promise<void> {
  const statuses = async () => (await viewerLog(page)).states.map(({ status }) => status);
  await expect.poll(statuses, { timeout }).toContain("reconnecting");
}

export async function expectMovingPicture(page: Page, timeout = 10_000): Promise<void> {
  const frame = () => page.evaluate(() => window.didideskProbe.last()?.frame ?? -1);
  await expect.poll(frame, { timeout }).toBeGreaterThanOrEqual(0);
  const first = await frame();
  await expect.poll(frame, { timeout }).toBeGreaterThan(first + 10);
}
