import { DEVICE_FINGERPRINT, DEVICE_KEY, newLogin, resetSdk } from "./support/fake-sdk.ts";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { proveHost, verifyClaimProof } from "@opendesk/grants";
import { type Machine, parseHostLogin } from "@opendesk/protocol";
import { json, refusal, serve } from "./support/fake-server.ts";
import { button, cleanup, click, render, see, settle, text } from "./support/ui.tsx";

const { Pair } = await import("../src/screens/pair.tsx");

const CODE = "#login=7KQ2M.ABCDE" + "a".repeat(38);
const machine = {
  machineId: "machine-0000000001",
  hostKey: "H".repeat(42) + "A",
  name: "Studio Mac",
  platform: "macos" as const,
};

const old: Machine = {
  id: "machine-0000000000",
  hostKey: "G".repeat(42) + "A",
  name: machine.name,
  platform: machine.platform,
  lastSeenAt: 1000,
  online: false,
};

async function pairingServer(
  claim?: () => Response,
  userId: string | null = "user-1",
  replace = () => json({ status: "replaced" }),
) {
  const code = parseHostLogin(CODE);
  if (!code) throw new Error("test code is invalid");
  const hostProof = await proveHost(code, machine);
  return serve({
    ["POST /api/machines/" + machine.machineId + "/replace"]: replace,
    "POST /api/pairings/lookup": () =>
      json({ pairingId: "pairing-00000001", ...(userId && { userId }), ...machine, hostProof }),
    "POST /api/devices": () => json({}, 201),
    "POST /api/pairings/pairing-00000001/claim": () =>
      claim ? claim() : json({ machineId: machine.machineId }),
  });
}

function show(fragment = CODE, machines: Machine[] = []) {
  return render(
    <Pair
      machines={machines}
      login={newLogin()}
      fragment={fragment}
      email="me@example.com"
      onPaired={() => undefined}
      clearLogin={() => undefined}
    />,
  );
}

async function selectOld() {
  const select = document.querySelector("select");
  if (!select) throw new Error("missing offline machine picker");
  await settle(() => {
    select.value = old.id;
    select.dispatchEvent(new Event("change", { bubbles: true }));
  });
}

beforeEach(() => {
  resetSdk();
  window.history.replaceState(null, "", "/add");
});
afterEach(cleanup);

describe("host sign-in", () => {
  test("only replaces the selected offline entry after claiming the new computer", async () => {
    const calls = await pairingServer();
    await show(CODE, [old]);
    await see("An offline computer has this name");
    expect(calls).toHaveLength(1);
    await selectOld();
    await click(button("Replace Studio Mac"));
    await see("The old offline entry was removed");
    expect(calls.slice(-2).map(({ path }) => path)).toEqual([
      "/api/pairings/pairing-00000001/claim",
      "/api/machines/" + machine.machineId + "/replace",
    ]);
    expect(calls.at(-1)?.body).toEqual({
      expectedUserId: "user-1",
      previous: { id: old.id, hostKey: old.hostKey, name: old.name, lastSeenAt: old.lastSeenAt },
      hostKey: machine.hostKey,
    });
  });

  test("offers to keep namesakes and never guesses between multiple matches", async () => {
    const calls = await pairingServer();
    await show(CODE, [old, { ...old, id: "another-old-machine" }]);
    await see("Keep both");
    expect(button("Replace offline entry").hasAttribute("disabled")).toBe(true);
    await show(CODE, [old]);
    expect(button("Replace offline entry").hasAttribute("disabled")).toBe(true);
    await selectOld();
    await show(CODE, [{ ...old, lastSeenAt: 2000 }]);
    expect(button("Replace offline entry").hasAttribute("disabled")).toBe(true);
    await click(button("Keep both"));
    await see("Studio Mac is ready");
    expect(calls.some(({ path }) => path.endsWith("/replace"))).toBe(false);
  });

  test("excludes active computers and other platforms", async () => {
    await pairingServer();
    await show(CODE, [
      { ...old, online: true },
      { ...old, platform: "linux" },
    ]);
    await see("Add computer");
    expect(text()).not.toContain("Replace offline entry");
  });

  test("failed claims leave existing machines alone", async () => {
    const calls = await pairingServer(() => refusal(410, "expired"));
    await show(CODE, [old]);
    await see("Keep both");
    await selectOld();
    await click(button("Replace Studio Mac"));
    await see("sign-in link has expired");
    expect(calls.some(({ path }) => path.endsWith("/replace"))).toBe(false);
  });

  test("explains an uncertain replacement without retrying the successful claim", async () => {
    let attempts = 0;
    const calls = await pairingServer(undefined, "user-1", () =>
      ++attempts === 1 ? refusal(409, "conflict") : json({ status: "replaced" }),
    );
    await show(CODE, [old]);
    await see("Keep both");
    await selectOld();
    await click(button("Replace Studio Mac"));
    await see("couldn't confirm removal");
    expect(text()).toContain("Studio Mac is ready");
    await click(button("Try replacement again"));
    await see("The old offline entry was removed");
    expect(calls.filter(({ path }) => path.endsWith("/claim"))).toHaveLength(1);
  });
  test("confirms the machine name, then registers this browser and claims", async () => {
    const calls = await pairingServer();
    await show();
    await see("Add Studio Mac?");
    expect(text()).toContain("me@example.com");
    expect(text()).not.toContain("Pairing code");
    expect(calls.map((call) => call.path)).toEqual(["/api/pairings/lookup"]);
    expect(calls[0]?.body).toEqual({ lookup: "7KQ2M", expectedUserId: "user-1" });

    await click(button("Add computer"));
    await see("Studio Mac is ready");
    expect(text()).toContain("Sign in as me@example.com on another device to connect.");
    expect(text()).toContain(DEVICE_FINGERPRINT);
    expect(text()).toContain("should show the same one");

    expect(calls.map((call) => call.path)).toEqual([
      "/api/pairings/lookup",
      "/api/devices",
      "/api/pairings/pairing-00000001/claim",
    ]);
    for (const call of calls) expect(call.body).toMatchObject({ expectedUserId: "user-1" });
    const registered = calls[1];
    expect(registered?.body).toMatchObject({
      device: { proof: "proof-for:https://desk.example.com" },
    });
    const claimed = calls.at(-1);
    if (!claimed) throw new Error("the dashboard made no claim");
    const { claim: body } = claimed.body as { claim: { issuerKey: string; claimProof: string } };
    expect(body.issuerKey).toBe(DEVICE_KEY);
    const code = parseHostLogin(CODE);
    const claim = { ...machine, issuerKey: DEVICE_KEY, issuerKind: "device" as const };
    expect(code && (await verifyClaimProof(code, claim, body.claimProof))).toBe(true);
  });

  test("stops before registration when the server cannot bind an account", async () => {
    const calls = await pairingServer(undefined, null);
    await show();
    await see("Update the server and dashboard");
    expect(calls.map(({ path }) => path)).toEqual(["/api/pairings/lookup"]);
    expect(text()).not.toContain("Studio Mac");
  });

  test("cannot approve an earlier preview after the account changes", async () => {
    await pairingServer(() => refusal(401, "unauthorized"));
    await show();
    await see("Add Studio Mac?");
    await click(button("Add computer"));
    await see("Your session ended");
    expect(text()).not.toContain("is ready");
  });

  test("cancelling makes no claim", async () => {
    const calls = await pairingServer();
    await show();
    await see("Add Studio Mac?");
    await click(button("Cancel"));
    expect(window.location.pathname).toBe("/machines");
    expect(calls.map((call) => call.path)).toEqual(["/api/pairings/lookup"]);
  });

  test("verifies the secret before showing a computer", async () => {
    const calls = await pairingServer();
    await show(CODE.replace("ABCDE", "FEDCB"));
    await see("couldn't verify this computer");
    expect(text()).not.toContain("Studio Mac");
    expect(JSON.stringify(calls)).not.toContain("FEDCB");
  });

  test("retries a temporary lookup failure without opening the link again", async () => {
    serve({ "POST /api/pairings/lookup": () => refusal(429, "rate-limited") });
    await show();
    await see("Too many attempts");
    const calls = await pairingServer();
    await click(button("Try again"));
    await see("Add Studio Mac?");
    expect(calls.map(({ path }) => path)).toEqual(["/api/pairings/lookup"]);
  });

  test("explains when the host is no longer waiting", async () => {
    serve({ "POST /api/pairings/lookup": () => refusal(404, "not-found") });
    await show();
    await see("sign-in link has expired");
  });

  test.each([
    [409, "conflict", "This link was already used"],
    [410, "expired", "sign-in link has expired"],
  ])("reports a claim refused with %i", async (status, code, message) => {
    await pairingServer(() => refusal(status, code));
    await show();
    await see("Add Studio Mac?");
    await click(button("Add computer"));
    await see(message);
    expect(text()).not.toContain("is ready");
  });

  test.each(["#login=7KQ2M", "#7KQ2M-ABCDE-FGHJK-MNPQR", CODE + "extra"])(
    "rejects invalid sign-in requests locally",
    async (fragment) => {
      const calls = await pairingServer();
      await show(fragment);
      await see("sign-in link is invalid");
      expect(calls).toEqual([]);
    },
  );

  test("shows installation instructions without a link", async () => {
    const calls = await pairingServer();
    await show("");
    await see("Install the host app");
    expect(text()).not.toContain("Pairing code");
    expect(calls).toEqual([]);
  });
});
