import { Database as Sqlite } from "bun:sqlite";
import { mkdirSync } from "node:fs";
import { dirname } from "node:path";
import { type Database, schema } from "@dididesk/server";
import { drizzle } from "drizzle-orm/bun-sqlite";
import { migrate } from "drizzle-orm/bun-sqlite/migrator";

export type OpenDatabase = { database: Database; close: () => void };

export function openDatabase(path: string, migrationsFolder: string): OpenDatabase {
  try {
    mkdirSync(dirname(path), { recursive: true });
    const sqlite = new Sqlite(path, { create: true, strict: true });
    sqlite.run("PRAGMA journal_mode = WAL");
    sqlite.run("PRAGMA synchronous = NORMAL");
    sqlite.run("PRAGMA busy_timeout = 5000");
    const database = drizzle(sqlite, { schema });
    migrate(database, { migrationsFolder });
    sqlite.run("PRAGMA foreign_keys = ON");
    return { database, close: () => sqlite.close() };
  } catch (error) {
    throw new Error(`cannot open the database at ${path}`, { cause: error });
  }
}
