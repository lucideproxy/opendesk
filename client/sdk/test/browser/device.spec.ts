import { expect, test } from "./harness.ts";

const MACHINE_ID = "machine_0123456789AB";
const openKey = async () => (await window.harness.openDevice("ada")).publicKey;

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
      const request = indexedDB.open("opendesk");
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

test("keeps keys in a database that an earlier version made", async ({ desk }) => {
  const { page } = desk;
  await desk.open();
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => {
        const request = indexedDB.open("opendesk", 1);
        request.addEventListener("upgradeneeded", () => {
          request.result.createObjectStore("devices");
          request.result.createObjectStore("hosts");
        });
        request.addEventListener("success", () => {
          request.result.close();
          resolve();
        });
      }),
  );
  const created = await page.evaluate(openKey);
  await desk.open();
  expect(await page.evaluate(openKey)).toBe(created);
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
