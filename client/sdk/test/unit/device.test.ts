import { beforeEach, expect, test } from "bun:test";
import { fromBase64Url, signingKeyFromSeed, verifyGrant, verifyKeyProof } from "@opendesk/grants";
import { type Device, StoredDevice } from "../../src/device/device.ts";
import { fingerprints, identities } from "./support/fixtures.ts";

const MACHINE_ID = "machine_0123456789AB";

let device: Device;

beforeEach(async () => {
  const key = await signingKeyFromSeed(fromBase64Url(identities.device.seed));
  device = await StoredDevice.create("user-1", key);
});

test("signs grants for one computer, to view and control unless told otherwise", async () => {
  const request = { machineId: MACHINE_ID, viewerKey: identities.stranger.publicKey };
  const grant = await device.signGrant(request);
  expect(await verifyGrant(grant, device.publicKey, MACHINE_ID)).toMatchObject({
    sub: "user-1",
    vk: identities.stranger.publicKey,
    perm: ["view", "control"],
  });
  const viewOnly = await device.signGrant({ ...request, permissions: ["view"] });
  expect(await verifyGrant(viewOnly, device.publicKey, MACHINE_ID)).toMatchObject({
    perm: ["view"],
  });
});

test("shows the fingerprint the host shows for the same key", () => {
  const shared = fingerprints.find(({ publicKey }) => publicKey === device.publicKey);
  expect(shared).toBeDefined();
  expect(device.fingerprint).toBe(shared?.fingerprint ?? "");
});

test("proves its key to one server only", async () => {
  for (const url of ["https://desk.example.com", new URL("https://desk.example.com/app/")]) {
    const proof = await device.proveKey(url);
    expect(await verifyKeyProof(proof, "https://desk.example.com")).toBe(device.publicKey);
    expect(await verifyKeyProof(proof, "https://other.example.com")).toBeNull();
  }
  await expect(device.proveKey("desk.example.com")).rejects.toMatchObject({
    code: "invalid-options",
  });
});
