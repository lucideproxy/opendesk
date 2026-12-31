import { Database as Sqlite } from "bun:sqlite";
import { expect, test } from "bun:test";
import { cp, rm } from "node:fs/promises";
import { join } from "node:path";
import { schema } from "@opendesk/server";
import { migrationsFolder } from "@opendesk/server/migrations";
import { openDatabase } from "../src/database.ts";
import { temporaryFolder } from "./support/selfhost-server.ts";

const MIGRATION = "0003_form_factor";

type Journal = { entries: { tag: string }[] };

test("machines paired before the migration survive it without a form factor", async () => {
  const folder = await temporaryFolder();
  try {
    const path = join(folder, "opendesk.sqlite");
    const earlier = join(folder, "migrations");
    await cp(migrationsFolder, earlier, { recursive: true });
    const journal = Bun.file(join(earlier, "meta/_journal.json"));
    const { entries, ...rest } = (await journal.json()) as Journal;
    const added = entries.findIndex(({ tag }) => tag === MIGRATION);
    expect(added).toBeGreaterThan(0);
    await Bun.write(journal, JSON.stringify({ ...rest, entries: entries.slice(0, added) }));
    openDatabase(path, earlier).close();

    const sqlite = new Sqlite(path);
    sqlite.run(
      "insert into user (id, name, email, email_verified, created_at, updated_at) values ('ada', 'Ada', 'ada@example.com', 0, 1, 1)",
    );
    sqlite.run(
      "insert into machines (id, name, platform, host_key, owner_id, pairing_id, issuer_key, issuer_kind, claim_proof, created_at, last_seen_at) values ('machine', 'Old Mac', 'macos', 'host', 'ada', 'pairing', 'issuer', 'device', 'proof', 1, 2)",
    );
    sqlite.close();

    const { database, close } = openDatabase(path, migrationsFolder);
    const machines = await database.select().from(schema.machines);
    close();
    expect(machines).toHaveLength(1);
    expect(machines[0]).toMatchObject({ id: "machine", lastSeenAt: 2, formFactor: null });
  } finally {
    await rm(folder, { recursive: true });
  }
});
