import { resetSdk } from "./support/fake-sdk.ts";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { json, refusal, serve } from "./support/fake-server.ts";
import {
  button,
  choose,
  cleanup,
  click,
  field,
  find,
  press,
  render,
  see,
  settle,
  text,
  type,
  until,
} from "./support/ui.tsx";

const { Machines } = await import("../src/screens/machines/machines.tsx");
const { MachinesProvider } = await import("../src/lib/machines.tsx");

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

function machinesServer(machines: unknown[], remove = () => noContent()) {
  return serve({
    "GET /api/machines": () => json(machines),
    [`PATCH /api/machines/${studio.id}`]: () => json(studio),
    [`DELETE /api/machines/${studio.id}`]: remove,
    [`DELETE /api/machines/${studio.id}/sessions`]: () => new Response(null, { status: 204 }),
  });
}

function noContent(): Response | Promise<Response> {
  return new Response(null, { status: 204 });
}

function renderMachines(): Promise<void> {
  return render(
    <MachinesProvider userId="user-1">
      <Machines />
    </MachinesProvider>,
  );
}

async function confirmRemoval(): Promise<void> {
  await renderMachines();
  await see("Studio Mac");
  await choose("More for Studio Mac", "Remove");
  await see("Remove Studio Mac?");
  button("Remove").focus();
  await click(button("Remove"));
}

beforeEach(resetSdk);
afterEach(cleanup);

describe("machine list", () => {
  test("explains how to add the first machine", async () => {
    machinesServer([]);
    await renderMachines();
    await see("No machines yet");
    expect(text()).toContain("Install OpenDesk on a computer");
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

  test.each([
    ["macos", "laptop", "MacBook"],
    ["macos", "all-in-one", "iMac"],
    ["macos", "mini", "Mac mini"],
    ["macos", "studio", "Mac Studio"],
    ["windows", "desktop", "Windows desktop"],
    ["windows", "laptop", "Windows laptop"],
    ["linux", "desktop", "Linux desktop"],
    ["linux", "laptop", "Linux laptop"],
    ["windows", undefined, "Windows computer"],
    ["macos", "future-device", "Mac"],
  ] as const)(
    "shows %s hardware %s even when offline or renamed",
    async (platform, formFactor, label) => {
      machinesServer([{ ...attic, name: "Work", platform, formFactor }]);
      await renderMachines();
      await see("Work");
      expect(find('[role="img"]', label).title).toBe(label);
      await choose("More for Work", "Details");
      await see(label);
    },
  );

  test("names each machine once and keeps its keys out of sight", async () => {
    const calls = machinesServer([studio]);
    await renderMachines();
    await see("Studio Mac");
    expect(calls[0]?.headers.get("x-opendesk-expected-user")).toBe("user-1");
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
  });

  test("removes a machine only after confirmation", async () => {
    const calls = machinesServer([studio]);
    await renderMachines();
    await see("Studio Mac");
    await choose("More for Studio Mac", "Remove");
    await see("Remove Studio Mac?");
    expect(calls.some((call) => call.method === "DELETE")).toBe(false);
    await click(button("Remove"));
    await until(() => calls.some((call) => call.method === "DELETE"), "the request");
    expect(calls.find((call) => call.method === "DELETE")?.path).toBe(`/api/machines/${studio.id}`);
  });

  test("keeps the dialog open, with focus on its button, until the removal is answered", async () => {
    const answer = Promise.withResolvers<Response>();
    const calls = machinesServer([studio, attic], () => answer.promise);
    await confirmRemoval();
    expect(button("Cancel").disabled).toBe(true);
    await settle(() => press(button("Remove"), "Escape"));
    await click(button("Remove"));
    expect(text()).toContain("Remove Studio Mac?");
    expect(calls.filter((call) => call.method === "DELETE")).toHaveLength(1);
    expect(button("Remove").getAttribute("aria-disabled")).toBe("true");
    expect(button("Remove").disabled).toBe(false);
    answer.resolve(refusal(500, "internal", "Out of order."));
    await see("Out of order.");
    expect(document.activeElement).toBe(button("Remove"));
    expect(button("Cancel").disabled).toBe(false);
    await click(button("Cancel"));
    await until(() => !text().includes("Remove Studio Mac?"), "the dialog to close");
    await settle();
    expect(document.activeElement).toBe(button("More for Studio Mac"));
  });

  test("moves focus to the heading when a machine is removed", async () => {
    const machines = [studio, attic];
    machinesServer(machines, () => {
      machines.shift();
      return noContent();
    });
    await confirmRemoval();
    await until(() => !text().includes("Studio Mac"), "the machine to go");
    await settle();
    expect(document.activeElement?.textContent).toBe("Machines");
  });

  test("moves focus to the heading when the last machine is removed", async () => {
    const machines = [studio];
    machinesServer(machines, () => {
      machines.shift();
      return noContent();
    });
    await confirmRemoval();
    await see("No machines yet");
    await settle();
    expect(document.activeElement?.textContent).toBe("No machines yet");
  });
});

describe("console setup", () => {
  test("offers vendor launchers and only opens paired companion computers", async () => {
    const { Consoles } = await import("../src/screens/consoles.tsx");
    machinesServer([
      studio,
      attic,
      { ...attic, id: "machine-0000000003", name: "Games", platform: "windows" },
    ]);
    await render(
      <MachinesProvider userId="user-1">
        <Consoles />
      </MachinesProvider>,
    );
    await see("Studio Mac");
    expect(text()).toContain("Games");
    expect(text()).not.toContain("Attic box");
    expect(document.querySelectorAll('a[href^="/connect/"]')).toHaveLength(1);
    expect(document.querySelector('a[href^="/connect/"]')?.getAttribute("href")).toBe(
      `/connect/${studio.id}`,
    );
    expect(find("a", "Open Xbox Remote Play").getAttribute("href")).toBe(
      "https://www.xbox.com/remoteplay",
    );
    expect(find("a", "Set up PS Remote Play").getAttribute("rel")).toContain("noreferrer");
  });
  test("reports standard gamepad buttons and ignores idle sticks and unplugged devices", async () => {
    const { readController } = await import("../src/screens/consoles.tsx");
    const pad = {
      connected: true,
      mapping: "standard",
      buttons: [{ pressed: true }],
      axes: [0.01, 0, -0.54, 1],
    } as const;
    expect(readController([null, pad])).toBe("A / × · Right stick (-54, 100)");
    expect(readController([{ ...pad, connected: false }])).toContain("Press a button");
    expect(readController([{ ...pad, mapping: "" }])).toContain("nonstandard");
  });
});

test("host installer links accept secure public links and same-origin paths", async () => {
  const { installerUrl } = await import("../src/components/host-downloads.tsx");
  expect(installerUrl("/downloads/mac.zip")).toBe("https://desk.example.com/downloads/mac.zip");
  expect(installerUrl("https://files.example.com/app.exe")).toBe(
    "https://files.example.com/app.exe",
  );
  for (const input of [
    undefined,
    "",
    "not a url",
    "//example.com",
    "https://user@example.com",
    "http://desk.example.com",
    "javascript:alert(1)",
  ])
    expect(installerUrl(input)).toBeNull();
});
