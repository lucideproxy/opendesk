import { DEVICE_KEY, resetSdk } from "./support/fake-sdk.ts";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { fingerprint, generateSigningKey, signKeyProof } from "@dididesk/grants";
import { json, refusal, serve } from "./support/fake-server.ts";
import { button, cleanup, click, field, render, see, text, type, until } from "./support/ui.tsx";

const { Account } = await import("../src/screens/settings/account.tsx");
const { Devices } = await import("../src/screens/settings/devices.tsx");
const { Projects } = await import("../src/screens/settings/projects.tsx");

const OTHER_KEY = "E".repeat(42) + "A";

function devicesServer() {
  return serve({
    "GET /api/devices": () =>
      json([
        { key: DEVICE_KEY, label: "Chrome on macOS", createdAt: 0 },
        { key: OTHER_KEY, label: "Safari on iPad", createdAt: 0 },
      ]),
    [`DELETE /api/devices/${OTHER_KEY}`]: () => new Response(null, { status: 204 }),
  });
}

beforeEach(resetSdk);
afterEach(cleanup);

const PROJECT = { key: OTHER_KEY, name: "Support portal", createdAt: 0 };

describe("authorized browsers", () => {
  test("shows the fingerprint of each key", async () => {
    devicesServer();
    await render(<Devices userId="user-1" />);
    await see("Safari on iPad");
    expect(text()).toContain(await fingerprint(OTHER_KEY));
    expect(text()).toContain(await fingerprint(DEVICE_KEY));
  });

  test("warns that removing reaches every Mac, then removes after confirmation", async () => {
    const calls = devicesServer();
    await render(<Devices userId="user-1" />);
    await see("Safari on iPad");
    await click(button("Remove Safari on iPad"));
    await see("It loses access to every Mac");
    expect(text()).toContain("A Mac that's offline removes it when it reconnects");
    expect(calls.some((call) => call.method === "DELETE")).toBe(false);
    await click(button("Remove"));
    await until(() => calls.some((call) => call.method === "DELETE"), "the removal");
  });
});

async function changePassword(answer: () => Response) {
  const calls = serve({ "POST /api/auth/change-password": answer });
  await render(<Account email="robin@example.com" />);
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
    expect(calls.find((call) => call.method === "POST")?.body).toEqual({
      currentPassword: "old-test-password",
      newPassword: "new-test-password",
      revokeOtherSessions: true,
    });
  });

  test("keeps the form open when the server refuses", async () => {
    await changePassword(() => json({ message: "Invalid password" }, 400));
    await see("Invalid password");
    expect(text()).toContain("Current password");
  });
});

async function fillProject(proof: string): Promise<void> {
  await render(<Projects />);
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
