import { type BrowserContextOptions, devices, expect, type Page } from "@playwright/test";
import { newCredentials } from "../lib/account.ts";
import { artifacts } from "../lib/build.ts";
import type { Host, HostOptions } from "../lib/host.ts";
import type { RunningServer } from "../lib/server.ts";
import { expectMovingPicture } from "../lib/viewer.ts";
import { type Lab, test } from "./lab.ts";

type Credentials = ReturnType<typeof newCredentials>;
type Session = { host: Host; page: Page; server: RunningServer; credentials: Credentials };

async function controlFromDashboard(
  lab: Lab,
  options?: BrowserContextOptions,
  hostOptions?: HostOptions,
): Promise<Session> {
  const server = await lab.server({ routes: ["direct"], dashboard: artifacts().dashboard });
  const host = await lab.host(server, hostOptions);
  const page = await lab.browserPage(server, options);
  const credentials = newCredentials();

  await page.goto(host.signInUrl);
  await page.getByRole("button", { name: "Create an account" }).click();
  await page.getByLabel("Name").fill("End to end");
  await page.getByLabel("Email").fill(credentials.email);
  await page.getByLabel("Password").fill(credentials.password);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByRole("heading", { name: `Add ${host.name}?` })).toBeVisible();
  await expect(page).toHaveURL(server.origin + "/add");
  await expect(page.getByLabel("Pairing code")).toHaveCount(0);
  await page.getByRole("button", { name: "Add computer", exact: true }).click();
  await host.ready();
  await page.getByRole("link", { name: "Connect" }).click();
  await expectMovingPicture(page);
  return { host, page, server, credentials };
}

test("a new user signs up, adds a computer and controls it from the dashboard", async ({ lab }) => {
  const { host, page } = await controlFromDashboard(lab);
  await expect(page.getByRole("button", { name: "Keyboard" })).toBeHidden();
  await page.keyboard.press("KeyQ");

  await expect.poll(() => host.events()).toContainEqual(expect.objectContaining({ code: "KeyQ" }));
});

test("a clean reinstall can replace the old offline computer and connect with its new key", async ({
  lab,
}) => {
  const { host, page, server } = await controlFromDashboard(lab);
  const list = async () => {
    const response = await page.request.get(server.origin + "/api/machines");
    expect(response.ok()).toBe(true);
    return (await response.json()) as { id: string; hostKey: string; online: boolean }[];
  };
  const [before] = await list();
  await page.goto(server.origin + "/machines");
  await host.stop();
  await expect.poll(list).toMatchObject([{ online: false }]);
  const fresh = await lab.host(server);
  await page.goto(fresh.signInUrl);
  await expect(page.getByRole("button", { name: "Keep both" })).toBeVisible();
  const replace = page.getByRole("button", { name: "Replace offline entry" });
  await expect(replace).toBeDisabled();
  await page.getByLabel("Offline computer to replace").selectOption({ index: 1 });
  await page.getByRole("button", { name: "Replace " + host.name }).click();
  await fresh.ready();
  await expect(page.getByText("The old offline entry was removed.")).toBeVisible();
  const machines = await list();
  expect(machines).toHaveLength(1);
  expect(machines[0]?.id).not.toBe(before?.id);
  expect(machines[0]?.hostKey).not.toBe(before?.hostKey);
  await page.getByRole("link", { name: "Connect" }).click();
  await expectMovingPicture(page);
  await page.mouse.move(640, 2);
  await page.getByRole("button", { name: "Stats" }).click();
  await expect(page.getByRole("complementary")).toContainText(/Data received[\d.]+ [kMG]?B/);
});

test("a phone connects right after signing in, until it is removed", async ({ lab }) => {
  const { page, server, credentials } = await controlFromDashboard(lab);
  const phone = await lab.browserPage(server, devices["Pixel 7"]);
  await phone.goto(server.origin);
  await phone.getByLabel("Email").fill(credentials.email);
  await phone.getByLabel("Password").fill(credentials.password);
  await phone.getByRole("button", { name: "Sign in" }).click();
  await phone.getByRole("link", { name: "Connect" }).click();
  await expectMovingPicture(phone);

  await page.goto(`${server.origin}/settings`);
  await page.getByRole("button", { name: /^Remove .*Android/ }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Remove" }).click();
  await expect(phone.getByLabel("Password")).toBeVisible();
  await phone.getByLabel("Email").fill(credentials.email);
  await phone.getByLabel("Password").fill(credentials.password);
  await phone.getByRole("button", { name: "Sign in" }).click();
  await expectMovingPicture(phone);
});

test("resolution and frame rate change while connected and are remembered", async ({ lab }) => {
  const { page } = await controlFromDashboard(lab);
  const video = page.locator("video");
  const size = () => video.evaluate((shown: HTMLVideoElement) => shown.videoWidth);
  const stats = page.getByRole("complementary");
  await expect.poll(size).toBe(1920);

  await page.mouse.move(640, 2);
  await page.getByRole("button", { name: "Stats" }).click();
  await page.mouse.move(640, 2);
  await page.getByRole("button", { name: "Quality" }).click();
  await expect(page.getByLabel("Quality mode")).toHaveValue("auto");
  await page.getByLabel("Display", { exact: true }).selectOption("Fill");
  await expect(video).toHaveCSS("object-fit", "cover");
  await page.getByLabel("Display", { exact: true }).selectOption("Fit");
  await expect(video).toHaveCSS("object-fit", "contain");
  await page.getByLabel("Resolution").selectOption("720p");
  await expect(page.getByLabel("Quality mode")).toHaveValue("manual");
  await page.getByLabel("Frame rate").selectOption("30 fps");
  await expect.poll(size).toBe(1280);
  await expect(stats).toContainText("1280 × 720");
  await expect(stats).toContainText(/rate(29|30|31) fps/);
  await page.getByLabel("Resolution").selectOption("1080p");
  await page.getByLabel("Frame rate").selectOption("60 fps");
  await expect.poll(size).toBe(1920);
  await expect(stats).toContainText(/rate(5[5-9]|6[0-5]) fps/);
  await page.getByLabel("Resolution").selectOption("720p");

  await page.keyboard.press("Escape");
  await expect(page.getByLabel("Resolution")).toBeHidden();
  await page.reload();
  await expectMovingPicture(page);
  await expect.poll(size).toBe(1280);
});

test("the Sound button turns the sound of the computer on and off", async ({ lab }) => {
  const { page } = await controlFromDashboard(lab, undefined, { sound: "tone" });
  const button = page.getByRole("button", { name: "Sound" });
  const packets = () => page.evaluate(() => window.opendeskRtc.soundPackets());
  await page.mouse.move(640, 2);
  await expect(button).toHaveAttribute("aria-pressed", "false");
  expect(await packets()).toBe(0);

  await button.click();
  await expect(button).toHaveAttribute("aria-pressed", "true");
  await expect.poll(packets).toBeGreaterThan(20);

  await page.mouse.move(640, 2);
  await button.click();
  await expect(button).toHaveAttribute("aria-pressed", "false");
  await page.waitForTimeout(300);
  const stopped = await packets();
  await page.waitForTimeout(500);
  expect(await packets()).toBe(stopped);
});

test("a phone taps, scrolls and types from the dashboard", async ({ lab }) => {
  const { host, page } = await controlFromDashboard(lab, devices["Pixel 7"]);
  const { width, height } = page.viewportSize() ?? { width: 0, height: 0 };
  const middle = { x: width / 2, y: height / 2 };
  const seen = async () => (await host.events()).filter(({ type }) => type !== "move");

  await page.touchscreen.tap(middle.x, middle.y);
  await expect.poll(seen).toMatchObject([
    { type: "button", button: 0, down: true },
    { type: "button", button: 0, down: false },
  ]);

  await page.getByRole("button", { name: "Keyboard" }).tap();
  await page.keyboard.insertText("Zoë 👋");
  await page
    .getByRole("button", { name: process.platform === "win32" ? "Windows key" : "Command" })
    .tap();
  await page.keyboard.insertText("c");
  await page.getByRole("button", { name: "Escape" }).tap();
  await expect
    .poll(async () => (await seen()).slice(2))
    .toMatchObject([
      { type: "text", text: "Zoë 👋" },
      { type: "key", code: "MetaLeft", down: true },
      { type: "key", code: "KeyC", down: true },
      { type: "key", code: "KeyC", down: false },
      { type: "key", code: "MetaLeft", down: false },
      { type: "key", code: "Escape", down: true },
      { type: "key", code: "Escape", down: false },
    ]);
  await page.getByRole("button", { name: "Hide keyboard" }).tap();

  const finger = await page.context().newCDPSession(page);
  const touch = (type: string, y?: number) =>
    finger.send("Input.dispatchTouchEvent", {
      type: type as "touchStart",
      touchPoints: y === undefined ? [] : [{ x: middle.x, y }],
    });
  await touch("touchStart", middle.y);
  await touch("touchMove", middle.y - 40);
  await touch("touchEnd");
  await expect.poll(async () => (await seen()).at(-1)).toMatchObject({ type: "wheel" });
});
