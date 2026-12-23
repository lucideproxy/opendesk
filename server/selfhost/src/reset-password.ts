import { schema } from "@dididesk/server";
import {
  chooseAccount,
  describePasswordReset,
  preparePasswordReset,
} from "@dididesk/server/password-reset";
import { eq } from "drizzle-orm";
import { openDatabase } from "./database.ts";
import type { Settings } from "./settings.ts";

export async function resetPassword(
  { configuration, databasePath, migrationsFolder }: Settings,
  email: string | undefined,
): Promise<string> {
  const { user, verification } = schema;
  const { database, close } = openDatabase(databasePath, migrationsFolder);
  try {
    const accounts = await database.select({ id: user.id, email: user.email }).from(user);
    const account = chooseAccount(accounts, email);
    const { token, record } = await preparePasswordReset(account.id, new Date());
    await database.delete(verification).where(eq(verification.value, account.id));
    await database.insert(verification).values(record);
    return describePasswordReset(account.email, configuration.publicOrigin, token);
  } finally {
    close();
  }
}
