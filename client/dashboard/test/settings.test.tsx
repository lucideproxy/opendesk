import { DEVICE_KEY, newLogin, resetSdk } from "./support/fake-sdk.ts";
import { afterEach, beforeEach, describe, expect, mock, test } from "bun:test";
import { fingerprint, generateSigningKey, signKeyProof } from "@opendesk/grants";
import { json, refusal, serve } from "./support/fake-server.ts";
import {
  button,
  cleanup,
  click,
  field,
  press,
  render,
  see,
  settle,
  text,
  type,
  until,
} from "./support/ui.tsx";

const { Account } = await import("../src/screens/settings/account.tsx");
const { Devices } = await import("../src/screens/settings/devices.tsx");
const { Projects } = await import("../src/screens/settings/projects.tsx");

const OTHER_KEY = "E".repeat(42) + "A";

function devicesServer(overrides: Parameters<typeof serve>[0] = {}) {
  return serve({
    "POST /api/devices": () => json({}, 201),
    "GET /api/devices": () =>
      json([
        { key: DEVICE_KEY, label: "Chrome on macOS", createdAt: 0 },
        { key: OTHER_KEY, label: "Safari on iPad", createdAt: 0 },
      ]),
    [`DELETE /api/devices/${DEVICE_KEY}`]: () => new Response(null, { status: 204 }),
    [`DELETE /api/devices/${OTHER_KEY}`]: () => new Response(null, { status: 204 }),
    ...overrides,
  });
}

async function renderDevices() {
  const signOut = mock(() => Promise.resolve());
  await render(<Devices login={newLogin()} onSignOut={signOut} />);
  await see("Safari on iPad");
  return signOut;
}

beforeEach(resetSdk);
afterEach(cleanup);

const PROJECT = { key: OTHER_KEY, name: "Support portal", createdAt: 0 };

describe("signed-in browsers", () => {
  test("registers this browser before listing, and shows each fingerprint", async () => {
    const calls = devicesServer();
    await renderDevices();
    expect(calls[0]?.method).toBe("POST");
    expect(calls.filter(({ method }) => method === "POST")).toHaveLength(1);
    expect(text()).toContain("Signed-in devices");
    expect(text()).toContain("Chrome on macOSThis browser");
    expect(text()).toContain(await fingerprint(OTHER_KEY));
    expect(text()).toContain(await fingerprint(DEVICE_KEY));
  });

  test("lists every device when this browser can't be registered", async () => {
    devicesServer({ "POST /api/devices": () => refusal(409, "conflict", "too many devices") });
    await renderDevices();
    expect(text()).toContain("Chrome on macOS");
    expect(text()).not.toContain("This browser");
    expect(text()).not.toContain("too many devices");
    await click(button("Remove Safari on iPad"));
    await see("Remove Safari on iPad?");
  });

  test("offers to load the list again after a failure", async () => {
    let attempts = 0;
    devicesServer({
      "GET /api/devices": () => {
        attempts += 1;
        if (attempts <= 2) return refusal(500, "internal", "Out of order.");
        return json([{ key: OTHER_KEY, label: "Safari on iPad", createdAt: 0 }]);
      },
    });
    await render(<Devices login={newLogin()} onSignOut={() => Promise.resolve()} />);
    await see("Out of order.");
    await click(button("Try again"));
    await see("Safari on iPad");
    expect(text()).not.toContain("Out of order.");
  });

  test("signs another browser out after confirmation", async () => {
    const calls = devicesServer();
    const signOut = await renderDevices();
    await click(button("Remove Safari on iPad"));
    await see("It's signed out and loses access to your computers.");
    expect(calls.some((call) => call.method === "DELETE")).toBe(false);
    await click(button("Remove"));
    await until(() => !text().includes("Remove Safari on iPad?"), "the dialog to close");
    expect(calls.slice(-2).map(({ method }) => method)).toEqual(["DELETE", "GET"]);
    expect(signOut).not.toHaveBeenCalled();
  });

  test("signs out here when this browser is removed", async () => {
    const calls = devicesServer();
    const signOut = await renderDevices();
    await click(button("Remove Chrome on macOS"));
    await see("This signs you out here.");
    expect(signOut).not.toHaveBeenCalled();
    await click(button("Remove"));
    await until(() => signOut.mock.calls.length === 1, "the sign-out");
    expect(calls.at(-1)?.path).toBe(`/api/devices/${DEVICE_KEY}`);
  });
});

async function changePassword(answer: () => Response | Promise<Response>) {
  const calls = serve({ "POST /api/auth/change-password": answer });
  await render(<Account userId="user-1" email="robin@example.com" />);
  await click(button("Change password"));
  await type(field("Current password"), "old-test-password");
  await type(field("New password"), "new-test-password");
  await click(button("Save"));
  return calls;
}

describe("changing the password", () => {
  test("signs out everywhere else and says it worked", async () => {
    const calls = await changePassword(() => json({ token: null }));
    await see("Password changed");
    expect(text()).not.toContain("Current password");
    expect(
      calls.find((call) => call.method === "POST")?.headers.get("x-opendesk-expected-user"),
    ).toBe("user-1");
    expect(calls.find((call) => call.method === "POST")?.body).toEqual({
      currentPassword: "old-test-password",
      newPassword: "new-test-password",
      revokeOtherSessions: true,
    });
  });

  test("can't be cancelled while the request runs", async () => {
    const answer = Promise.withResolvers<Response>();
    await changePassword(() => answer.promise);
    expect(button("Cancel").disabled).toBe(true);
    await settle(() => press(field("New password"), "Escape"));
    expect(text()).toContain("Current password");
    answer.resolve(json({ token: null }));
    await see("Password changed");
  });

  test("keeps the form open when the server refuses", async () => {
    await changePassword(() => json({ message: "Invalid password" }, 400));
    await see("Invalid password");
    expect(text()).toContain("Current password");
  });
});

async function fillProject(proof: string): Promise<void> {
  await render(<Projects userId="user-1" />);
  await click(button("Add project"));
  await type(field("Project name"), "Support portal");
  await type(field("Key proof"), proof);
  await click(button("Add"));
}

async function addProject(answer: () => Response) {
  const key = await generateSigningKey();
  const proof = await signKeyProof(key, "https://desk.example.com");
  const projects: unknown[] = [];
  const calls = serve({
    "GET /api/projects": () => json(projects),
    "POST /api/projects": () => {
      const response = answer();
      if (response.ok) projects.push(PROJECT);
      return response;
    },
  });
  await fillProject(`  ${proof}\n`);
  return { calls, proof };
}

describe("registering a project", () => {
  test("sends the proof, closes the form and lists the new key's fingerprint", async () => {
    const { calls, proof } = await addProject(() => json(PROJECT, 201));
    await see(await fingerprint(OTHER_KEY));
    await until(() => !text().includes("Key proof"), "the form to close");
    const sent = calls.find((call) => call.method === "POST");
    expect(sent?.body).toEqual({ proof, name: "Support portal" });
    expect(sent?.headers.get("x-opendesk-expected-user")).toBe("user-1");
  });

  test("keeps the form open when another account signed in meanwhile", async () => {
    await addProject(() => refusal(401, "unauthorized", "The signed-in account changed."));
    await see("The signed-in account changed.");
    expect(text()).toContain("Key proof");
  });

  test("says the proof may have expired", async () => {
    await addProject(() => refusal(400, "bad-request"));
    await see("It may have expired");
  });

  test("says when the key belongs to someone else", async () => {
    await addProject(() => refusal(409, "conflict", "this key is registered to someone else"));
    await see("This key is registered to someone else.");
  });

  test("does not send something that is not a proof", async () => {
    const calls = serve({ "GET /api/projects": () => json([]) });
    await fillProject(OTHER_KEY);
    await see("Paste the whole proof");
    expect(calls.some((call) => call.method === "POST")).toBe(false);
  });
});

test("relay usage shows the account reservation and limit in minutes", async () => {
  const { RelayUsage } = await import("../src/screens/settings/relay-usage.tsx");
  const calls = serve({
    "GET /api/usage": () => json({ month: "2026-12", reservedSeconds: 622, limitSeconds: 1500 }),
  });
  await render(<RelayUsage userId="owner" />);
  await see("10 min 22 s of 25 min");
  expect(text()).toContain("UTC");
  expect(text()).not.toContain("Resets");
  expect(calls[0]?.headers.get("x-opendesk-expected-user")).toBe("owner");
  expect(document.querySelector("progress")?.value).toBe(622);
});

test("a daily relay allowance shows its UTC day and reset time", async () => {
  const { RelayUsage } = await import("../src/screens/settings/relay-usage.tsx");
  serve({
    "GET /api/usage": () =>
      json({
        month: "2026-12",
        day: "2026-12-31",
        resetsAt: "2027-01-01T00:00:00.000Z",
        reservedSeconds: 600,
        limitSeconds: 1800,
        cloudflare: null,
      }),
  });
  await render(<RelayUsage userId="owner" />);
  await see("10 min of 30 min");
  expect(text()).toContain("31");
  expect(text()).toContain("2026 (UTC)");
  expect(text()).toMatch(/Resets .*1.*UTC/);
  expect(text()).toContain("Cloudflare relay data is temporarily unavailable.");
});

test("relay bytes can be reported without enforcing a time allowance", async () => {
  const { RelayUsage } = await import("../src/screens/settings/relay-usage.tsx");
  serve({
    "GET /api/usage": () =>
      json({
        month: "2026-12",
        reservedSeconds: 0,
        limitSeconds: null,
        cloudflare: {
          ingressBytes: 125,
          egressBytes: 34,
          from: "2026-12-30T00:00:00Z",
          to: "2026-12-31T00:00:00Z",
        },
      }),
  });
  await render(<RelayUsage userId="owner" />);
  await see("125 bytes");
  expect(text()).toContain("34 bytes");
  expect(text()).toContain("Cloudflare may sample");
  expect(document.querySelector("progress")).toBeNull();
});
