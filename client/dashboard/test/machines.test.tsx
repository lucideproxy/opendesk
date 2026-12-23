import {
  DEVICE_FINGERPRINT,
  DEVICE_KEY,
  enrollment,
  pinned,
  resetSdk,
} from "./support/fake-sdk.ts";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { DidideskError } from "@dididesk/client";
import { json, serve } from "./support/fake-server.ts";
import {
  button,
  choose,
  cleanup,
  click,
  field,
  find,
  render,
  see,
  text,
  type,
  settle,
  until,
} from "./support/ui.tsx";
import type { ReactNode } from "react";

const { Machines } = await import("../src/screens/machines/machines.tsx");
const { MachinesProvider } = await import("../src/lib/machines.tsx");
const { Authorize } = await import("../src/screens/authorize.tsx");

const HOST_KEY = "H".repeat(42) + "A";
const studio = {
  id: "machine-0000000001",
  name: "Studio Mac",
  platform: "macos",
  hostKey: HOST_KEY,
  online: true,
  lastSeenAt: Date.now(),
};
const attic = {
  id: "machine-0000000002",
  name: "Attic box",
  platform: "linux",
  hostKey: HOST_KEY,
  online: false,
  lastSeenAt: Date.now() - 3 * 86_400_000,
};

const registered = () => json([{ key: DEVICE_KEY, label: "Chrome", createdAt: 0 }]);

function machinesServer(machines: unknown[], devices = registered) {
  return serve({
    "GET /api/machines": () => json(machines),
    "GET /api/devices": devices,
    "POST /api/devices": () => json({}, 201),
    [`PATCH /api/machines/${studio.id}`]: () => json(studio),
    [`DELETE /api/machines/${studio.id}`]: () => new Response(null, { status: 204 }),
    [`DELETE /api/machines/${studio.id}/sessions`]: () => new Response(null, { status: 204 }),
  });
}

function renderSignedIn(screen: ReactNode): Promise<void> {
  return render(<MachinesProvider userId="user-1">{screen}</MachinesProvider>);
}

function renderMachines(): Promise<void> {
  return renderSignedIn(<Machines userId="user-1" />);
}

beforeEach(() => {
  resetSdk();
  pinned.set(studio.id, HOST_KEY);
  pinned.set(attic.id, HOST_KEY);
});
afterEach(cleanup);

describe("machine list", () => {
  test("explains how to add the first machine", async () => {
    machinesServer([]);
    await renderMachines();
    await see("No machines yet");
    expect(text()).toContain("Install Dididesk on your Mac");
    expect(field("Server address").value).toBe("https://desk.example.com");
  });

  test("offers to connect only to machines that are online", async () => {
    machinesServer([studio, attic]);
    await renderMachines();
    await see("Attic box");
    expect(find("a", "Connect to Studio Mac").getAttribute("href")).toBe(`/connect/${studio.id}`);
    expect(text()).toContain("Last seen 3 days ago");
    expect(button("Connect").disabled).toBe(true);
  });

  test("names each machine once and keeps its keys out of sight", async () => {
    machinesServer([studio]);
    await renderMachines();
    await see("Studio Mac");
    expect(text().split("Studio Mac")).toHaveLength(2);
    expect(text()).not.toContain(HOST_KEY);
    await choose("More for Studio Mac", "Details");
    await see("Host key");
    expect(field("Host key").value).toBe(HOST_KEY);
    expect(field("Machine ID").value).toBe(studio.id);
  });

  test("offers to disconnect people only from a machine that is online", async () => {
    machinesServer([attic]);
    await renderMachines();
    await see("Attic box");
    await click(button("More for Attic box"));
    await see("Details");
    expect(text()).not.toContain("Disconnect everyone");
  });

  test("asks for authorization when this browser has no pinned key", async () => {
    pinned.delete(studio.id);
    machinesServer([studio]);
    await renderMachines();
    await see("Authorize");
  });

  test("does not trust a host key that differs from the pinned one", async () => {
    machinesServer([{ ...studio, hostKey: "X".repeat(42) + "A" }]);
    await renderMachines();
    await see("Authorize");
  });

  test("asks for authorization after this browser was removed from the account", async () => {
    machinesServer([studio], () => json([]));
    await renderMachines();
    await see("Authorize");
  });

  test("renames a machine", async () => {
    const calls = machinesServer([studio]);
    await renderMachines();
    await see("Studio Mac");
    await choose("More for Studio Mac", "Rename");
    const input = document.querySelector<HTMLInputElement>('input[name="name"]');
    if (!input) throw new Error("no rename field");
    await type(input, "  Edit suite ");
    await click(button("Save"));
    await until(() => calls.some((call) => call.method === "PATCH"), "the rename request");
    expect(calls.find((call) => call.method === "PATCH")?.body).toEqual({ name: "Edit suite" });
  });

  test("disconnects everyone after confirmation, keeping the machine", async () => {
    const calls = machinesServer([studio]);
    await renderMachines();
    await see("Studio Mac");
    await choose("More for Studio Mac", "Disconnect everyone");
    await see("Disconnect everyone from Studio Mac?");
    expect(calls.some((call) => call.method === "DELETE")).toBe(false);
    await click(button("Disconnect"));
    await until(() => calls.some((call) => call.method === "DELETE"), "the request");
    expect(calls.find((call) => call.method === "DELETE")?.path).toBe(
      `/api/machines/${studio.id}/sessions`,
    );
    expect(pinned.has(studio.id)).toBe(true);
  });

  test("removes a machine only after confirmation, then forgets its key", async () => {
    const calls = machinesServer([studio]);
    await renderMachines();
    await see("Studio Mac");
    await choose("More for Studio Mac", "Remove");
    await see("Remove Studio Mac?");
    expect(calls.some((call) => call.method === "DELETE")).toBe(false);
    await click(button("Remove"));
    await until(() => !pinned.has(studio.id), "the key to be forgotten");
    expect(calls.some((call) => call.method === "DELETE")).toBe(true);
  });
});

async function submitRecoveryCode(code: string): Promise<void> {
  await see("Recovery code");
  await type(field("Recovery code"), code);
  await click(button("Authorize"));
}

describe("authorizing a browser", () => {
  const RECOVERY = "0123456789ABCDEFGHJKMNPQRS";

  test("registers this browser, then enrolls it with the host", async () => {
    const calls = machinesServer([studio]);
    await renderSignedIn(<Authorize machineId={studio.id} userId="user-1" />);
    await submitRecoveryCode(RECOVERY.toLowerCase());
    await see("This browser can now connect to Studio Mac.");
    expect(text()).toContain(DEVICE_FINGERPRINT);
    expect(calls.some((call) => call.path === "/api/devices" && call.method === "POST")).toBe(true);
    expect(enrollment.calls[0]?.machineId).toBe(studio.id);
    expect(enrollment.calls[0]?.recoveryCode.replaceAll("-", "")).toBe(RECOVERY);
    expect(JSON.stringify(calls)).not.toContain("01234");
  });

  test("says the code does not match when the host refuses it", async () => {
    machinesServer([studio]);
    enrollment.error = new DidideskError("unauthorized", "refused");
    await renderSignedIn(<Authorize machineId={studio.id} userId="user-1" />);
    await submitRecoveryCode(RECOVERY);
    await see("That recovery code doesn't match Studio Mac");
  });

  test("says when the machine has to be switched on", async () => {
    machinesServer([studio]);
    enrollment.error = new DidideskError("host-offline", "offline");
    await renderSignedIn(<Authorize machineId={studio.id} userId="user-1" />);
    await submitRecoveryCode(RECOVERY);
    await see("Studio Mac is offline");
    await settle();
  });
});
