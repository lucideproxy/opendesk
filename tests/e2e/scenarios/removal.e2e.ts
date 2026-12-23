import { expect, type Page } from "@playwright/test";
import { onlineMachines, registerDevice, removeDevice } from "../lib/account.ts";
import { expectStatus, viewerLog } from "../lib/viewer.ts";
import { expectHostToEndTheSession, ignoreServerClose } from "./deaf-viewer.ts";
import { proveKey, test } from "./lab.ts";
import { connect, connectAndWatch, pairedSession } from "./session.ts";

const QUIET_MS = 5000;

function lastFrame(page: Page) {
  return page.evaluate(() => window.didideskProbe.last()?.frame ?? null);
}

async function expectPictureToFreeze(page: Page): Promise<void> {
  await page.waitForTimeout(500);
  const stopped = await lastFrame(page);
  await page.waitForTimeout(QUIET_MS);
  expect(await lastFrame(page)).toBe(stopped);
}

test("removing a watching device stops its picture and it does not come back", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { viewer, machine } = await pairedSession(lab, server);
  const owner = await lab.viewer(server, viewer.account);
  await connectAndWatch(viewer, machine);

  await removeDevice(owner.page, server.origin, viewer.deviceKey);

  expect(await expectStatus(viewer.page, "closed")).toMatchObject({ reason: "access-removed" });
  const states = (await viewerLog(viewer.page)).states.length;
  await expectPictureToFreeze(viewer.page);
  expect((await viewerLog(viewer.page)).states).toHaveLength(states);

  await registerDevice(viewer.page, server.origin, await proveKey(viewer.page));
  await connect(viewer, machine);
  expect(await expectStatus(viewer.page, "closed")).toMatchObject({ reason: "unauthorized" });
});

test("the host ends a removed device's session even if the viewer ignores the server", async ({
  lab,
}) => {
  const server = await lab.server({ routes: ["direct"] });
  const { host, viewer, machine } = await pairedSession(lab, server);
  const owner = await lab.viewer(server, viewer.account);
  await ignoreServerClose(viewer.context);
  await connectAndWatch(viewer, machine);

  await expectHostToEndTheSession(host, () =>
    removeDevice(owner.page, server.origin, viewer.deviceKey),
  );

  await expectPictureToFreeze(viewer.page);
});

test("the host refuses a device that was removed while it was offline", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { host, viewer, machine } = await pairedSession(lab, server);
  const owner = await lab.viewer(server, viewer.account);
  await connectAndWatch(viewer, machine);
  await viewer.page.evaluate(() => window.didideskViewer.close());

  await host.stop();
  await removeDevice(owner.page, server.origin, viewer.deviceKey);
  await host.start();
  await expect.poll(() => onlineMachines(owner.page, server.origin)).toContain(machine.machineId);
  await registerDevice(viewer.page, server.origin, await proveKey(viewer.page));
  await connect(viewer, machine);

  expect(await expectStatus(viewer.page, "closed")).toMatchObject({ reason: "unauthorized" });
});
