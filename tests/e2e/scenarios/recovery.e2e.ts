import { expect } from "@playwright/test";
import { expectStatus } from "../lib/viewer.ts";
import { test } from "./lab.ts";
import { connect, connectAndWatch, pairedSession } from "./session.ts";

test("refuses a new browser until it presents the recovery code", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { host, viewer, machine } = await pairedSession(lab, server);
  const recoveryCode = await host.recoveryCode();
  const newBrowser = await lab.viewer(server, viewer.account);
  expect(newBrowser.deviceKey).not.toBe(viewer.deviceKey);

  await connect(newBrowser, machine);
  expect(await expectStatus(newBrowser.page, "closed")).toMatchObject({ reason: "unauthorized" });

  await newBrowser.page.evaluate(
    ([machineId, code]) => window.didideskViewer.enroll(machineId, code),
    [machine.machineId, recoveryCode] as const,
  );
  await connectAndWatch(newBrowser, machine);
});
