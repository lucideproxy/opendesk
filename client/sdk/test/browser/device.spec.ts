import { expect, test } from "./harness.ts";

const MACHINE_ID = "machine_0123456789AB";
const HOST_KEY = "A".repeat(43);

test("keeps one unexportable device key per user across reloads", async ({ desk }) => {
  const { page } = desk;
  await desk.open();
  const created = await page.evaluate(async () => {
    const devices = await Promise.all([
      window.harness.openDevice("ada"),
      window.harness.openDevice("ada"),
      window.harness.openDevice("grace"),
    ]);
    return devices.map(({ publicKey }) => publicKey);
  });
  expect(created[0]).toBe(created[1]);
  expect(created[0]).not.toBe(created[2]);
  await desk.open();
  const reopened = await page.evaluate(async () => {
    const { publicKey } = await window.harness.openDevice("ada");
    const database = await new Promise<IDBDatabase>((resolve) => {
      const request = indexedDB.open("dididesk");
      request.addEventListener("success", () => resolve(request.result));
    });
    const stored = await new Promise<{ privateKey: CryptoKey }>((resolve) => {
      const request = database.transaction("devices").objectStore("devices").get("ada");
      request.addEventListener("success", () => resolve(request.result as never));
    });
    return { publicKey, isExtractable: stored.privateKey.extractable };
  });
  expect(reopened).toEqual({ publicKey: created[0], isExtractable: false });
});

test("keeps pinned host keys per user and machine", async ({ desk }) => {
  const { page } = desk;
  await desk.open();
  await page.evaluate(
    async ([machineId, hostKey]) => {
      const device = await window.harness.openDevice("ada");
      await device.pinHostKey(machineId, hostKey);
    },
    [MACHINE_ID, HOST_KEY] as const,
  );
  await desk.open();
  const pinned = await page.evaluate(async (machineId) => {
    const ada = await window.harness.openDevice("ada");
    const grace = await window.harness.openDevice("grace");
    const before = [await ada.hostKey(machineId), await grace.hostKey(machineId)];
    await ada.unpinHostKey(machineId);
    return [...before, await ada.hostKey(machineId)];
  }, MACHINE_ID);
  expect(pinned).toEqual([HOST_KEY, null, null]);
});

test("signs a grant with the stored key", async ({ desk }) => {
  await desk.open();
  const claims = await desk.page.evaluate(async (machineId) => {
    const device = await window.harness.openDevice("ada");
    const token = await device.signGrant({ machineId, viewerKey: device.publicKey });
    const payload = token.split(".")[1] ?? "";
    const text = atob(payload.replaceAll("-", "+").replaceAll("_", "/"));
    return { ...(JSON.parse(text) as object), publicKey: device.publicKey };
  }, MACHINE_ID);
  const { publicKey } = claims;
  expect(claims).toMatchObject({
    iss: publicKey,
    vk: publicKey,
    sub: "ada",
    aud: MACHINE_ID,
    perm: ["view", "control"],
  });
});
