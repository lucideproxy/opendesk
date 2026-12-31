import { runInDurableObject } from "cloudflare:test";
import { env } from "cloudflare:workers";
import { afterEach, beforeAll, expect, test, vi } from "vitest";
import { connectViewer, migrateDatabase, registerMachine } from "./registry.ts";

beforeAll(migrateDatabase);
afterEach(() => vi.restoreAllMocks());

test("a room records the address of a viewer and does not keep it", async () => {
  const written = vi.spyOn(console, "info").mockImplementation(() => {});
  const machine = await registerMachine();
  const address = "2001:db8::7";
  const { socket } = await connectViewer(machine, { "cf-connecting-ip": address });
  await socket.next();
  const entries = written.mock.calls.map(([line]) => JSON.parse(String(line)) as unknown);
  expect(entries).toEqual([
    expect.objectContaining({ level: "info", event: "viewer.admitted", ip: address }),
  ]);
  const room = env.MACHINE_ROOMS.getByName(machine.machineId);
  const attachments = await runInDurableObject(room, (_instance, state) =>
    state.getWebSockets().map((peer): unknown => peer.deserializeAttachment()),
  );
  expect(attachments).toEqual([expect.objectContaining({ role: "viewer", ready: true })]);
  expect(JSON.stringify(attachments)).not.toContain(address);
});
