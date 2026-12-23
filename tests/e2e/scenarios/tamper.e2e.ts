import { expect, type BrowserContext } from "@playwright/test";
import { expectStatus } from "../lib/viewer.ts";
import { test } from "./lab.ts";
import { connect, pairedSession } from "./session.ts";

type Signal = { type: string; sdp?: string; code?: string };
type Traffic = { fromViewer: Signal[]; toViewer: Signal[]; changed: number };

const FINGERPRINT = /(a=fingerprint:sha-256 )([0-9A-F]{2})/g;

async function tamperWith(context: BrowserContext, target: "session.offer" | "session.answer") {
  const traffic: Traffic = { fromViewer: [], toViewer: [], changed: 0 };
  const relay = (seen: Signal[], data: string | Buffer): string | Buffer => {
    if (typeof data !== "string" || !data.startsWith("{")) return data;
    const message = JSON.parse(data) as Signal;
    seen.push(message);
    if (message.type !== target || !message.sdp) return data;
    const sdp = message.sdp.replace(FINGERPRINT, (_match, prefix: string, byte: string) => {
      traffic.changed += 1;
      return `${prefix}${byte === "00" ? "01" : "00"}`;
    });
    return JSON.stringify({ ...message, sdp });
  };
  await context.routeWebSocket(/\/api\/signal\//, (viewerSide) => {
    const serverSide = viewerSide.connectToServer();
    viewerSide.onMessage((data) => serverSide.send(relay(traffic.fromViewer, data)));
    serverSide.onMessage((data) => viewerSide.send(relay(traffic.toViewer, data)));
  });
  return traffic;
}

const tampered = { type: "session.end", code: "tampered" };

test("the viewer refuses an offer whose fingerprint was changed", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { viewer, machine } = await pairedSession(lab, server);
  const traffic = await tamperWith(viewer.context, "session.offer");

  await connect(viewer, machine);

  expect(await expectStatus(viewer.page, "closed")).toMatchObject({ reason: "tampered" });
  expect(traffic.changed).toBeGreaterThan(0);
  await expect.poll(() => traffic.fromViewer).toContainEqual(expect.objectContaining(tampered));
  expect(traffic.fromViewer.map((message) => message.type)).not.toContain("session.answer");
  expect(await viewer.page.evaluate(() => window.didideskProbe.last())).toBeNull();
});

test("the host refuses an answer whose fingerprint was changed", async ({ lab }) => {
  const server = await lab.server({ routes: ["direct"] });
  const { viewer, machine } = await pairedSession(lab, server);
  const traffic = await tamperWith(viewer.context, "session.answer");

  await connect(viewer, machine);

  expect(await expectStatus(viewer.page, "closed")).toMatchObject({ reason: "tampered" });
  expect(traffic.changed).toBeGreaterThan(0);
  expect(traffic.toViewer).toContainEqual(expect.objectContaining(tampered));
  expect(await viewer.page.evaluate(() => window.didideskProbe.last())).toBeNull();
});
