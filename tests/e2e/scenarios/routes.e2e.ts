import { expect, type Page } from "@playwright/test";
import type { Route } from "@dididesk/protocol";
import {
  expectMovingPicture,
  expectReconnecting,
  expectStatus,
  latestState,
  viewerLog,
} from "../lib/viewer.ts";
import { type Lab, test } from "./lab.ts";
import { connectAndWatch, pairedSession } from "./session.ts";

async function relayedLab(lab: Lab) {
  const first = await lab.relay("first relay");
  const second = await lab.relay("second relay");
  const server = await lab.server({
    routes: ["cloudflare", "coturn", "direct"],
    routeTimeoutMs: 2500,
    cloudflare: await lab.cloudflare(first),
    coturn: second,
  });
  return { first, second, ...(await pairedSession(lab, server)) };
}

function selectedPair(page: Page) {
  return page.evaluate(() => window.didideskRtc.selectedPair());
}

async function triedRoutes(page: Page): Promise<(Route | null)[]> {
  const { states } = await viewerLog(page);
  return states.flatMap((state) => (state.status === "connecting" ? [state.route] : []));
}

test("uses the first relay when it works", async ({ lab }) => {
  const { first, viewer, machine } = await relayedLab(lab);

  await connectAndWatch(viewer, machine);

  expect(await latestState(viewer.page)).toMatchObject({ route: "cloudflare", relayed: true });
  expect((await selectedPair(viewer.page))?.local).toMatchObject({
    type: "relay",
    url: first.url,
  });
});

test("moves on to the second relay when the first is dead", async ({ lab }) => {
  const { first, second, viewer, machine } = await relayedLab(lab);
  await first.switchOff();

  await connectAndWatch(viewer, machine);

  expect(await triedRoutes(viewer.page)).toEqual(["cloudflare", "coturn"]);
  expect(await latestState(viewer.page)).toMatchObject({ route: "coturn", relayed: true });
  expect((await selectedPair(viewer.page))?.local).toMatchObject({
    type: "relay",
    url: second.url,
  });
});

test("connects directly when both relays are dead", async ({ lab }) => {
  const { first, second, viewer, machine } = await relayedLab(lab);
  await first.switchOff();
  await second.switchOff();

  await connectAndWatch(viewer, machine);

  expect(await triedRoutes(viewer.page)).toEqual(["cloudflare", "coturn", "direct"]);
  expect(await latestState(viewer.page)).toMatchObject({ route: "direct", relayed: false });
  const pair = await selectedPair(viewer.page);
  expect(pair?.local.type).not.toBe("relay");
  expect(pair?.remote.type).not.toBe("relay");
});

test("recovers over the second relay when the first is switched off mid session", async ({
  lab,
}) => {
  test.setTimeout(60_000);
  const { first, second, viewer, machine } = await relayedLab(lab);
  await connectAndWatch(viewer, machine);
  expect((await selectedPair(viewer.page))?.local.url).toBe(first.url);

  await first.switchOff();

  await expectReconnecting(viewer.page);
  await expectStatus(viewer.page, "connected", 20_000);
  await expectMovingPicture(viewer.page);
  expect(await latestState(viewer.page)).toMatchObject({ route: "coturn", relayed: true });
  expect((await selectedPair(viewer.page))?.local.url).toBe(second.url);
});
