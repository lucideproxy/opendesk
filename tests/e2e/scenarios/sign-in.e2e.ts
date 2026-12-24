import { expect } from "@playwright/test";
import { expectStatus } from "../lib/viewer.ts";
import { test } from "./lab.ts";
import { connect, connectAndWatch, pairedSession } from "./session.ts";

test("signing in on another browser is enough to connect", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { viewer, machine } = await pairedSession(lab, server);
  const newBrowser = await lab.viewer(server, viewer.account);
  expect(newBrowser.deviceKey).not.toBe(viewer.deviceKey);

  await connectAndWatch(newBrowser, machine);
});

test("another account can't connect, even when it knows the machine", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"], openSignup: true });
  const { machine } = await pairedSession(lab, server);
  const stranger = await lab.viewer(server);

  await connect(stranger, machine);
  expect(await expectStatus(stranger.page, "closed")).toMatchObject({
    reason: "server-unreachable",
  });
});
