import { expect, type Page } from "@playwright/test";
import type { PairedMachine } from "@opendesk/client/pairing";
import { onlineMachines, registerDevice, removeDevice, signIn } from "../lib/account.ts";
import type { RunningServer } from "../lib/server.ts";
import { expectStatus, viewerLog } from "../lib/viewer.ts";
import { expectHostToEndTheSession, ignoreServerClose } from "./deaf-viewer.ts";
import { proveKey, test, type ViewerHandle } from "./lab.ts";
import { connect, connectAndWatch, pairedSession } from "./session.ts";

const QUIET_MS = 5000;

function lastFrame(page: Page) {
  return page.evaluate(() => window.opendeskProbe.last()?.frame ?? null);
}

async function expectPictureToFreeze(page: Page): Promise<void> {
  await page.waitForTimeout(500);
  const stopped = await lastFrame(page);
  await page.waitForTimeout(QUIET_MS);
  expect(await lastFrame(page)).toBe(stopped);
}

async function expectToNeedSignIn(
  viewer: ViewerHandle,
  machine: PairedMachine,
  server: RunningServer,
): Promise<void> {
  await connect(viewer, machine);
  const refused = await expectStatus(viewer.page, "closed");
  expect(refused).toMatchObject({ reason: "server-unreachable" });

  await signIn(viewer.page, server.origin, viewer.account);
  await registerDevice(viewer.page, server.origin, await proveKey(viewer.page));
  await connectAndWatch(viewer, machine);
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

  await expectToNeedSignIn(viewer, machine, server);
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

test("a device removed while the host was offline has to sign in again", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { host, viewer, machine } = await pairedSession(lab, server);
  const owner = await lab.viewer(server, viewer.account);
  await connectAndWatch(viewer, machine);
  await viewer.page.evaluate(() => window.opendeskViewer.close());

  await host.stop();
  await removeDevice(owner.page, server.origin, viewer.deviceKey);
  await host.start();
  await expect.poll(() => onlineMachines(owner.page, server.origin)).toContain(machine.machineId);

  await expectToNeedSignIn(viewer, machine, server);
});
