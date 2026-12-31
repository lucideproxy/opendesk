import { applyD1Migrations, evictDurableObject, runInDurableObject } from "cloudflare:test";
import { env } from "cloudflare:workers";
import { randomId } from "@opendesk/grants";
import { type Peer, schema } from "@opendesk/server";
import { eq } from "drizzle-orm";
import { expect, test, vi } from "vitest";
import {
  connectHost,
  connectViewer,
  database,
  migrateDatabase,
  registerMachine,
} from "./registry.ts";

const MIGRATION = "0003_form_factor.sql";

async function readMachine(machineId: string) {
  const [machine] = await database
    .select({ formFactor: schema.machines.formFactor, lastSeenAt: schema.machines.lastSeenAt })
    .from(schema.machines)
    .where(eq(schema.machines.id, machineId));
  return machine;
}

test("machines paired before the migration survive it without a form factor", async () => {
  const added = env.TEST_MIGRATIONS.findIndex(({ name }) => name === MIGRATION);
  expect(added).toBeGreaterThan(0);
  await applyD1Migrations(env.DB, env.TEST_MIGRATIONS.slice(0, added));
  const machineId = randomId();
  await env.DB.batch([
    env.DB.prepare(
      "insert into user (id, name, email, email_verified, created_at, updated_at) values ('ada', 'Ada', 'legacy@example.com', 0, 1, 1)",
    ),
    env.DB.prepare(
      "insert into machines (id, name, platform, host_key, owner_id, pairing_id, issuer_key, issuer_kind, claim_proof, created_at, last_seen_at) values (?, 'Old Mac', 'macos', 'host', 'ada', 'pairing', 'issuer', 'device', 'proof', 1, 2)",
    ).bind(machineId),
  ]);
  await migrateDatabase();
  expect(await readMachine(machineId)).toEqual({ formFactor: null, lastSeenAt: 2 });
});

test("a form factor outlives hibernation and hosts attached before the update", async () => {
  await migrateDatabase();
  const machine = await registerMachine();
  const { machineId } = machine;
  const host = await connectHost(machine, "studio");
  await host.next();
  const admitted = await readMachine(machineId);
  expect(admitted?.formFactor).toBe("studio");

  const room = env.MACHINE_ROOMS.getByName(machineId);
  await runInDurableObject(room, (_instance, state) => {
    for (const socket of state.getWebSockets()) {
      const { formFactor, ...legacy } = socket.deserializeAttachment() as Peer & {
        formFactor?: string;
      };
      expect(formFactor).toBe("studio");
      socket.serializeAttachment(legacy);
    }
  });
  await evictDurableObject(room);
  const { socket: viewer } = await connectViewer(machine);
  expect(JSON.parse(await viewer.next())).toMatchObject({ hostOnline: true });

  await database
    .update(schema.machines)
    .set({ lastSeenAt: 1 })
    .where(eq(schema.machines.id, machineId));
  host.close();
  await vi.waitFor(async () => {
    expect((await readMachine(machineId))?.lastSeenAt).toBeGreaterThan(1);
  });
  expect((await readMachine(machineId))?.formFactor).toBe("studio");
});
