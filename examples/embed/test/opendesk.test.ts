import { afterAll, beforeAll, describe, expect, spyOn, test } from "bun:test";
import { generateSigningKey, signGrant, verifyGrant } from "@opendesk/grants";
import * as v from "valibot";
import { cutOffUser } from "../src/machines/cut-off.ts";
import { GrantResponse, Machine, Machines } from "../src/shared/api.ts";
import { announceComputer, formatCode } from "./support/computer.ts";
import { type OpenDesk, startOpenDesk } from "./support/opendesk-server.ts";
import { openSignaling } from "./support/signaling.ts";
import { createSite, type Visitor } from "./support/site.ts";

let openDesk: OpenDesk;

beforeAll(async () => {
  openDesk = await startOpenDesk();
});

afterAll(async () => {
  await openDesk.stop();
});

async function createRegisteredSite() {
  const site = await createSite(openDesk.origin);
  await openDesk.registerProject(site.projectKey);
  return { site, ada: await site.signedIn("ada") };
}

async function pair(visitor: Visitor) {
  const computer = await announceComputer(openDesk.origin, "Studio Mac");
  const response = await visitor.request("POST", "/api/machines", { code: computer.code });
  expect(response.status).toBe(201);
  return { computer, machine: v.parse(Machine, await response.json()) };
}

async function requestGrant(visitor: Visitor, machineId: string, access: "view" | "control") {
  const { publicKey: viewerKey } = await generateSigningKey();
  const response = await visitor.request("POST", `/api/machines/${machineId}/grant`, {
    viewerKey,
    access,
  });
  expect(response.status).toBe(200);
  const { grant } = v.parse(GrantResponse, await response.json());
  return { grant, viewerKey };
}

describe("a paying user with a real OpenDesk server", () => {
  test("pairs a computer that then trusts the site's project key", async () => {
    const { site, ada } = await createRegisteredSite();

    const { computer, machine } = await pair(ada);
    const listed = await ada.request("GET", "/api/machines");

    expect(machine).toMatchObject({ machineId: computer.machineId, hostKey: computer.hostKey });
    expect(v.parse(Machines, await listed.json())).toEqual([machine]);
    expect(await computer.pinnedIssuer()).toEqual({
      key: site.projectKey.publicKey,
      kind: "project",
    });
  });

  test("gets a grant that verifies for that computer and viewer key", async () => {
    const { site, ada } = await createRegisteredSite();
    const { machine } = await pair(ada);
    const { publicKey } = site.projectKey;

    const control = await requestGrant(ada, machine.machineId, "control");
    const view = await requestGrant(ada, machine.machineId, "view");

    const claims = await verifyGrant(control.grant, publicKey, machine.machineId);
    expect(claims).toMatchObject({
      sub: "ada",
      vk: control.viewerKey,
      perm: ["view", "control"],
    });
    expect((claims?.exp ?? 0) - (claims?.iat ?? 0)).toBe(120);
    expect((await verifyGrant(view.grant, publicKey, machine.machineId))?.perm).toEqual(["view"]);
    expect(await verifyGrant(view.grant, publicKey, "another-machine-000")).toBeNull();
  });

  test("is admitted by the server with that grant and with no other key's", async () => {
    const { ada } = await createRegisteredSite();
    const { computer, machine } = await pair(ada);
    const { machineId } = machine;
    const host = await openSignaling(openDesk.origin, machineId, "host", await computer.token());

    const { grant, viewerKey } = await requestGrant(ada, machineId, "control");
    const viewer = await openSignaling(openDesk.origin, machineId, "viewer", grant);
    const forged = await signGrant(await generateSigningKey(), {
      sub: "ada",
      aud: machineId,
      vk: viewerKey,
      perm: ["view"],
    });

    expect(viewer?.hostOnline).toBe(true);
    expect(await openSignaling(openDesk.origin, machineId, "viewer", forged)).toBeNull();
    viewer?.close();
    host?.close();
  });

  test("removes a computer, which drops its viewers and refuses new grants", async () => {
    const { ada } = await createRegisteredSite();
    const { computer, machine } = await pair(ada);
    const { machineId } = machine;
    const before = await requestGrant(ada, machineId, "control");
    const viewer = await openSignaling(openDesk.origin, machineId, "viewer", before.grant);
    expect(viewer).not.toBeNull();

    const removal = await ada.request("DELETE", `/api/machines/${machineId}`);

    expect(removal.status).toBe(204);
    expect(await viewer?.closed).toBe(4001);
    expect(await openSignaling(openDesk.origin, machineId, "viewer", before.grant)).toBeNull();
    const host = await openSignaling(openDesk.origin, machineId, "host", await computer.token());
    expect(host).toBeNull();
    const listed = await ada.request("GET", "/api/machines");
    expect(await listed.json()).toEqual([]);
  });
});

describe("cutting off a user whose subscription lapsed", () => {
  test("ends every session and keeps the computers paired", async () => {
    const { site, ada } = await createRegisteredSite();
    const sessions = [];
    for (const { computer, machine } of [await pair(ada), await pair(ada)]) {
      const { machineId } = machine;
      const host = await openSignaling(openDesk.origin, machineId, "host", await computer.token());
      const { grant } = await requestGrant(ada, machineId, "control");
      const viewer = await openSignaling(openDesk.origin, machineId, "viewer", grant);
      sessions.push({ machineId, host, viewer });
    }

    await cutOffUser(site.config, site.machines, "ada");

    for (const { machineId, host, viewer } of sessions) {
      expect(await viewer?.closed).toBe(4001);
      await host?.toldToDisconnect;
      const { grant } = await requestGrant(ada, machineId, "control");
      const back = await openSignaling(openDesk.origin, machineId, "viewer", grant);
      expect(back?.hostOnline).toBe(true);
      back?.close();
      host?.close();
    }
    expect(site.machines.list("ada")).toHaveLength(2);
  });
});

describe("pairing that must not work", () => {
  test("a computer the site cannot store is unpaired again", async () => {
    const { site, ada } = await createRegisteredSite();
    const computer = await announceComputer(openDesk.origin, "Studio Mac");
    spyOn(site.machines, "save").mockImplementationOnce(() => {
      throw new Error("database is locked");
    });

    const response = await ada.request("POST", "/api/machines", { code: computer.code });

    expect(response.status).toBe(502);
    expect(await computer.pinnedIssuer()).toBeNull();
    const host = await openSignaling(
      openDesk.origin,
      computer.machineId,
      "host",
      await computer.token(),
    );
    expect(host).toBeNull();
    await pair(ada);
    expect(site.machines.list("ada")).toHaveLength(1);
  });

  test("a code no computer is showing", async () => {
    const { ada } = await createRegisteredSite();

    const response = await ada.request("POST", "/api/machines", {
      code: "ZZZZZ-ZZZZZ-ZZZZZ-ZZZZZ",
    });

    expect(response.status).toBe(404);
  });

  test("a mistyped code leaves the computer unclaimed", async () => {
    const { site, ada } = await createRegisteredSite();
    const computer = await announceComputer(openDesk.origin, "Studio Mac");

    const response = await ada.request("POST", "/api/machines", {
      code: formatCode(computer.lookup, "0".repeat(15)),
    });

    expect(response.status).toBe(422);
    expect(await computer.pinnedIssuer()).toBeNull();
    expect(site.machines.list("ada")).toEqual([]);
  });
});
