import { expect, type Page } from "@playwright/test";
import type { Route } from "@opendesk/protocol";
import {
  expectMovingPicture,
  expectReconnecting,
  expectStatus,
  latestState,
  viewerLog,
} from "../lib/viewer.ts";
import { type Lab, test } from "./lab.ts";
import { connectAndWatch, pairedSession } from "./session.ts";

const RELAYS_FIRST: Route[] = ["cloudflare", "coturn", "direct"];
const DIRECT_FIRST: Route[] = ["direct", "cloudflare", "coturn"];

async function relayedLab(lab: Lab, routes = RELAYS_FIRST) {
  const first = await lab.relay("first relay");
  const second = await lab.relay("second relay");
  const server = await lab.server({
    routes,
    routeTimeoutMs: 2500,
    cloudflare: await lab.cloudflare(first),
    coturn: second,
  });
  return { first, second, ...(await pairedSession(lab, server)) };
}

function blockDirectConnections(page: Page) {
  return page.evaluate(() => {
    window.RTCPeerConnection = class extends window.RTCPeerConnection {
      constructor(configuration?: RTCConfiguration) {
        super({ ...configuration, iceTransportPolicy: "relay" });
      }
    };
  });
}

function selectedPair(page: Page) {
  return page.evaluate(() => window.opendeskRtc.selectedPair());
}

async function triedRoutes(page: Page): Promise<(Route | null)[]> {
  const { states } = await viewerLog(page);
  return states.flatMap((state) => (state.status === "connecting" ? [state.route] : []));
}

test("connects directly without touching a relay when direct comes first", async ({ lab }) => {
  const { viewer, machine } = await relayedLab(lab, DIRECT_FIRST);

  await connectAndWatch(viewer, machine);

  expect(await triedRoutes(viewer.page)).toEqual(["direct"]);
  expect(await latestState(viewer.page)).toMatchObject({ route: "direct", relayed: false });
});

test("falls back to a relay where direct is blocked, and starts there next time", async ({
  lab,
}) => {
  const { first, viewer, machine } = await relayedLab(lab, DIRECT_FIRST);
  await blockDirectConnections(viewer.page);

  await connectAndWatch(viewer, machine);

  expect(await triedRoutes(viewer.page)).toEqual(["direct", "cloudflare"]);
  expect(await latestState(viewer.page)).toMatchObject({ route: "cloudflare", relayed: true });
  expect((await selectedPair(viewer.page))?.local.url).toBe(first.url);

  await viewer.page.evaluate(() => window.opendeskViewer.close());
  await connectAndWatch(viewer, machine);
  expect(await triedRoutes(viewer.page)).toEqual(["cloudflare"]);
});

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
