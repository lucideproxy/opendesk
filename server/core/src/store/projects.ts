import type { Project } from "@opendesk/protocol";
import { and, asc, eq, inArray, notExists, sql } from "drizzle-orm";
import type { Database } from "../database/database.ts";
import { machines, projects } from "../database/schema.ts";

export const MAX_PROJECTS_PER_USER = 100;

const project = { key: projects.key, name: projects.name, createdAt: projects.createdAt };

export function listProjects(database: Database, userId: string): Promise<Project[]> {
  return Promise.resolve(
    database
      .select(project)
      .from(projects)
      .where(eq(projects.userId, userId))
      .orderBy(asc(projects.createdAt)),
  );
}

export async function isProject(database: Database, key: string): Promise<boolean> {
  const found = await database
    .select({ key: projects.key })
    .from(projects)
    .where(eq(projects.key, key));
  return found.length > 0;
}

export async function findProjectOwner(database: Database, key: string): Promise<string | null> {
  const [found] = await database
    .select({ userId: projects.userId })
    .from(projects)
    .where(eq(projects.key, key));
  return found?.userId ?? null;
}

export async function isProjectOf(
  database: Database,
  userId: string,
  key: string,
): Promise<boolean> {
  const found = await database
    .select({ key: projects.key })
    .from(projects)
    .where(and(eq(projects.key, key), eq(projects.userId, userId)));
  return found.length > 0;
}

export async function saveProject(
  database: Database,
  entry: Project & { userId: string },
): Promise<Project | null> {
  const { userId, key, name, createdAt } = entry;
  const [saved] = await database
    .insert(projects)
    .select(
      sql`select ${key}, ${userId}, ${name}, ${createdAt}
        where (select count(*) from ${projects} where ${projects.userId} = ${userId}) < ${MAX_PROJECTS_PER_USER}
          or exists (select 1 from ${projects} where ${projects.key} = ${key})`,
    )
    .onConflictDoUpdate({
      target: projects.key,
      set: { name },
      setWhere: eq(projects.userId, userId),
    })
    .returning(project);
  return saved ?? null;
}

function ownedMachines(database: Database, userId: string, key: string) {
  const owned = database
    .select({ key: projects.key })
    .from(projects)
    .where(and(eq(projects.key, key), eq(projects.userId, userId)));
  return inArray(machines.projectKey, owned);
}

export async function listProjectMachines(
  database: Database,
  userId: string,
  key: string,
): Promise<string[]> {
  const found = await database
    .select({ id: machines.id })
    .from(machines)
    .where(ownedMachines(database, userId, key));
  return found.map(({ id }) => id);
}

export async function deleteProject(
  database: Database,
  userId: string,
  key: string,
): Promise<string[]> {
  const machineIds: string[] = [];
  while (await isProjectOf(database, userId, key)) {
    machineIds.push(...(await deleteProjectMachines(database, userId, key)));
    await deleteEmptyProject(database, userId, key);
  }
  return machineIds;
}

async function deleteProjectMachines(
  database: Database,
  userId: string,
  key: string,
): Promise<string[]> {
  const deleted = await database
    .delete(machines)
    .where(ownedMachines(database, userId, key))
    .returning({ id: machines.id });
  return deleted.map(({ id }) => id);
}

async function deleteEmptyProject(database: Database, userId: string, key: string): Promise<void> {
  const remaining = database
    .select({ id: machines.id })
    .from(machines)
    .where(eq(machines.projectKey, key));
  await database
    .delete(projects)
    .where(and(eq(projects.key, key), eq(projects.userId, userId), notExists(remaining)));
}
