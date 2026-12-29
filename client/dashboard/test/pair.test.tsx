import { DEVICE_FINGERPRINT, DEVICE_KEY, newLogin, resetSdk } from "./support/fake-sdk.ts";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { proveHost, verifyClaimProof } from "@opendesk/grants";
import { parsePairingCode } from "@opendesk/protocol";
import { json, refusal, serve } from "./support/fake-server.ts";
import { button, cleanup, click, field, render, see, text, type } from "./support/ui.tsx";

const { Pair } = await import("../src/screens/pair.tsx");

const CODE = "7KQ2M-ABCDE-FGHJK-MNPQR";
const machine = {
  machineId: "machine-0000000001",
  hostKey: "H".repeat(42) + "A",
  name: "Studio Mac",
  platform: "macos" as const,
};

async function pairingServer(claim?: () => Response) {
  const code = parsePairingCode(CODE);
  if (!code) throw new Error("test code is invalid");
  const hostProof = await proveHost(code, machine);
  return serve({
    "POST /api/pairings/lookup": () =>
      json({ pairingId: "pairing-00000001", ...machine, hostProof }),
    "POST /api/devices": () => json({}, 201),
    "POST /api/pairings/pairing-00000001/claim": () =>
      claim ? claim() : json({ machineId: machine.machineId }),
  });
}

async function findMachine(code: string): Promise<void> {
  await type(field("Pairing code"), code);
  await click(button("Continue"));
}

beforeEach(() => {
  resetSdk();
  window.history.replaceState(null, "", "/pair");
});
afterEach(cleanup);

describe("pairing", () => {
  test("confirms the machine name, then registers this browser and claims", async () => {
    const calls = await pairingServer();
    await render(<Pair login={newLogin()} onPaired={() => undefined} />);
    await findMachine("7kq2m abcde fghjk mnpqr");
    await see("Pair Studio Mac?");
    expect(calls.map((call) => call.path)).toEqual(["/api/pairings/lookup"]);
    expect(calls[0]?.body).toEqual({ lookup: "7KQ2M" });

    await click(button("Pair"));
    await see("Studio Mac is paired");
    expect(text()).toContain("Sign in on any browser or phone to connect.");
    expect(text()).toContain(DEVICE_FINGERPRINT);
    expect(text()).toContain("should show the same one");

    expect(calls.map((call) => call.path)).toEqual([
      "/api/pairings/lookup",
      "/api/devices",
      "/api/pairings/lookup",
      "/api/pairings/pairing-00000001/claim",
    ]);
    const registered = calls[1];
    expect(registered?.body).toMatchObject({ proof: "proof-for:https://desk.example.com" });
    const claimed = calls.at(-1);
    const body = claimed?.body as { issuerKey: string; claimProof: string };
    expect(body.issuerKey).toBe(DEVICE_KEY);
    const code = parsePairingCode(CODE);
    const claim = { ...machine, issuerKey: DEVICE_KEY, issuerKind: "device" as const };
    expect(code && (await verifyClaimProof(code, claim, body.claimProof))).toBe(true);
  });

  test("takes the code from the URL fragment and removes it from the address bar", async () => {
    await pairingServer();
    window.history.replaceState(null, "", `/pair#${CODE.toLowerCase()}`);
    await render(<Pair login={newLogin()} onPaired={() => undefined} />);
    await see("Pair Studio Mac?");
    expect(window.location.hash).toBe("");
  });

  test("explains that the code in an old link may be expired", async () => {
    serve({ "POST /api/pairings/lookup": () => refusal(404, "not-found") });
    window.history.replaceState(null, "", `/pair#${CODE}`);
    await render(<Pair login={newLogin()} onPaired={() => undefined} />);
    await see("Codes work once and expire after 5 minutes");
    expect(field("Pairing code").value).toBe(CODE);
    expect(window.location.hash).toBe("");
  });

  test("never sends the secret part of the code", async () => {
    const calls = await pairingServer();
    await render(<Pair login={newLogin()} onPaired={() => undefined} />);
    await findMachine(CODE);
    await see("Pair Studio Mac?");
    await click(button("Pair"));
    await see("is paired");
    expect(JSON.stringify(calls)).not.toContain("ABCDE");
  });

  test("says a mistyped secret is wrong and shows no machine", async () => {
    await pairingServer();
    await render(<Pair login={newLogin()} onPaired={() => undefined} />);
    await findMachine("7KQ2M-ABCDE-FGHJK-MNPQS");
    await see("That code is wrong");
    expect(text()).not.toContain("Studio Mac");
  });

  test("explains that an unknown code may be expired or used", async () => {
    serve({ "POST /api/pairings/lookup": () => refusal(404, "not-found") });
    await render(<Pair login={newLogin()} onPaired={() => undefined} />);
    await findMachine(CODE);
    await see("Codes work once and expire after 5 minutes");
  });

  test.each([
    [409, "conflict", "Open the OpenDesk settings there, remove that access, then pair again."],
    [410, "expired", "This code has expired"],
  ])("reports a claim refused with %i", async (status, code, message) => {
    await pairingServer(() => refusal(status, code));
    await render(<Pair login={newLogin()} onPaired={() => undefined} />);
    await findMachine(CODE);
    await see("Pair Studio Mac?");
    await click(button("Pair"));
    await see(message);
    expect(text()).not.toContain("is paired");
  });

  test("does not call the server for an incomplete code", async () => {
    const calls = await pairingServer();
    await render(<Pair login={newLogin()} onPaired={() => undefined} />);
    await findMachine("7KQ2M");
    await see("15 are missing");
    expect(calls).toEqual([]);
  });
});
