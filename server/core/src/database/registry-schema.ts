import type { FormFactor, IssuerKind, Platform, Route } from "@opendesk/protocol";
import { sql } from "drizzle-orm";
import { check, index, integer, primaryKey, sqliteTable, text } from "drizzle-orm/sqlite-core";
import { user } from "./auth-schema.ts";

export const devices = sqliteTable(
  "devices",
  {
    userId: text("user_id")
      .notNull()
      .references(() => user.id, { onDelete: "cascade" }),
    key: text("key").notNull(),
    label: text("label").notNull(),
    createdAt: integer("created_at").notNull(),
    sessionId: text("session_id"),
  },
  (table) => [
    primaryKey({ columns: [table.userId, table.key] }),
    index("devices_session_id").on(table.sessionId),
  ],
);

export const projects = sqliteTable(
  "projects",
  {
    key: text("key").primaryKey(),
    userId: text("user_id")
      .notNull()
      .references(() => user.id, { onDelete: "cascade" }),
    name: text("name").notNull(),
    createdAt: integer("created_at").notNull(),
  },
  (table) => [index("projects_user_id").on(table.userId)],
);

export const pairings = sqliteTable(
  "pairings",
  {
    id: text("id").primaryKey(),
    lookup: text("lookup").notNull().unique(),
    machineId: text("machine_id").notNull(),
    hostKey: text("host_key").notNull(),
    name: text("name").notNull(),
    platform: text("platform").$type<Platform>().notNull(),
    hostProof: text("host_proof").notNull(),
    pollTokenHash: text("poll_token_hash").notNull(),
    expiresAt: integer("expires_at").notNull(),
  },
  (table) => [index("pairings_expires_at").on(table.expiresAt)],
);

export const machines = sqliteTable(
  "machines",
  {
    id: text("id").primaryKey(),
    name: text("name").notNull(),
    platform: text("platform").$type<Platform>().notNull(),
    hostKey: text("host_key").notNull(),
    ownerId: text("owner_id").references(() => user.id, { onDelete: "cascade" }),
    projectKey: text("project_key").references(() => projects.key, { onDelete: "cascade" }),
    projectUser: text("project_user"),
    pairingId: text("pairing_id").notNull().unique(),
    issuerKey: text("issuer_key").notNull(),
    issuerKind: text("issuer_kind").$type<IssuerKind>().notNull(),
    claimProof: text("claim_proof").notNull(),
    createdAt: integer("created_at").notNull(),
    lastSeenAt: integer("last_seen_at"),
    formFactor: text("form_factor").$type<FormFactor>(),
  },
  (table) => [
    index("machines_owner_id").on(table.ownerId),
    index("machines_project").on(table.projectKey, table.projectUser),
    check(
      "machines_one_owner",
      sql`(${table.ownerId} is null) = (${table.projectKey} is not null and ${table.projectUser} is not null)`,
    ),
  ],
);

export const relayUsage = sqliteTable(
  "relay_usage",
  {
    userHash: text("user_hash").notNull(),
    month: text("month").notNull(),
    seconds: integer("seconds").notNull(),
  },
  (table) => [primaryKey({ columns: [table.userHash, table.month] })],
);

export const relayLeases = sqliteTable(
  "relay_leases",
  {
    id: text("id").primaryKey(),
    machineId: text("machine_id").notNull(),
    accountHash: text("account_hash").notNull(),
    route: text("route").$type<Route>().notNull(),
    revocation: text("revocation"),
    startedAt: integer("started_at").notNull(),
    endedAt: integer("ended_at"),
    dueAt: integer("due_at").notNull(),
    guardKeys: text("guard_keys", { mode: "json" }).$type<string[]>(),
  },
  (table) => [index("relay_leases_machine_due").on(table.machineId, table.dueAt)],
);
