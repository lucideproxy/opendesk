import { expect } from "@playwright/test";
import type { PairedMachine } from "@opendesk/client/pairing";
import type { Host, HostOptions } from "../lib/host.ts";
import type { RunningServer } from "../lib/server.ts";
import { expectMovingPicture, expectStatus } from "../lib/viewer.ts";
import type { Lab, ViewerHandle } from "./lab.ts";

export type Permissions = ("view" | "control")[];

export async function pair(viewer: ViewerHandle, host: Host): Promise<PairedMachine> {
  const machine = await viewer.page.evaluate(
    (code) => window.opendeskViewer.claim(code),
    new URL(host.signInUrl).hash,
  );
  await host.ready();
  return machine;
}

export async function connect(
  viewer: ViewerHandle,
  machine: PairedMachine,
  permissions?: Permissions,
): Promise<void> {
  const { machineId, hostKey } = machine;
  await viewer.page.evaluate((options) => window.opendeskViewer.connect(options), {
    machineId,
    hostKey,
    ...(permissions && { permissions }),
  });
}

export async function connectAndWatch(
  viewer: ViewerHandle,
  machine: PairedMachine,
  permissions?: Permissions,
): Promise<void> {
  await connect(viewer, machine, permissions);
  await expectStatus(viewer.page, "connected");
  await expectMovingPicture(viewer.page);
}

export async function pairedSession(lab: Lab, server: RunningServer, options?: HostOptions) {
  const host = await lab.host(server, options);
  const viewer = await lab.viewer(server);
  const machine = await pair(viewer, host);
  expect(machine.name).toBe(host.name);
  return { host, viewer, machine };
}
