import { resetSdk } from "./support/fake-sdk.ts";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { json, serve } from "./support/fake-server.ts";
import { cleanup, render, see, settle, text, type } from "./support/ui.tsx";

const { AppShell } = await import("../src/components/shell/app-shell.tsx");
const { MachinesProvider } = await import("../src/lib/machines.tsx");

const machine = (id: string, name: string, online: boolean) => ({
  id,
  name,
  platform: "macos",
  hostKey: "H".repeat(42) + "A",
  online,
  lastSeenAt: null,
});

function press(target: EventTarget, key: string, ctrlKey = false): Promise<void> {
  return settle(() => {
    target.dispatchEvent(new KeyboardEvent("keydown", { key, ctrlKey, bubbles: true }));
  });
}

async function openSwitcher(): Promise<HTMLInputElement> {
  await render(
    <MachinesProvider userId="user-1">
      <AppShell
        name="OpenDesk"
        email="a@example.com"
        pathname="/machines"
        onSignOut={() => undefined}
      >
        content
      </AppShell>
    </MachinesProvider>,
  );
  await press(window, "k", true);
  await see("Studio Mac");
  const input = document.querySelector<HTMLInputElement>('[role="combobox"]');
  if (!input) throw new Error("the switcher did not open");
  return input;
}

beforeEach(() => {
  resetSdk();
  window.history.replaceState(null, "", "/settings");
  serve({
    "GET /api/machines": () =>
      json([
        machine("machine-0000000001", "Studio Mac", true),
        { ...machine("machine-0000000002", "Attic Mac", false), formFactor: "laptop" },
      ]),
  });
});
afterEach(cleanup);

describe("quick switcher", () => {
  test.each(["laptop", "MacBook"])("finds a renamed MacBook by %s", async (query) => {
    const input = await openSwitcher();
    await type(input, query);
    const options = document.querySelectorAll('[role="option"]');
    expect(options).toHaveLength(1);
    expect(options[0]?.textContent).toContain("Attic Mac");
  });

  test("filters by name and connects to an online machine with the keyboard", async () => {
    const input = await openSwitcher();
    await type(input, "studio");
    const options = [...document.querySelectorAll('[role="option"]')];
    expect(options).toHaveLength(1);
    await press(input, "Enter");
    expect(window.location.pathname).toBe("/connect/machine-0000000001");
  });

  test("moves with the arrows and leaves an offline machine on the machines page", async () => {
    const input = await openSwitcher();
    await press(input, "ArrowDown");
    await press(input, "Enter");
    expect(window.location.pathname).toBe("/machines");
  });

  test("says when nothing matches", async () => {
    const input = await openSwitcher();
    await type(input, "zzz");
    expect(text()).toContain("No results");
  });
});
