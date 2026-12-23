import { execFileSync } from "node:child_process";
import { parseArgs } from "node:util";
import {
  chooseAccount,
  describePasswordReset,
  preparePasswordReset,
} from "@dididesk/server/password-reset";
import * as v from "valibot";
import { unstable_readConfig } from "wrangler";

const Accounts = v.tuple([
  v.object({ results: v.array(v.object({ id: v.string(), email: v.string() })) }),
]);

const { values, positionals } = parseArgs({
  allowPositionals: true,
  options: {
    config: { type: "string", short: "c", default: "wrangler.jsonc" },
    local: { type: "boolean", default: false },
  },
});

function quote(value: string): string {
  return `'${value.replaceAll("'", "''")}'`;
}

function execute(statement: string): unknown {
  const place = values.local ? "--local" : "--remote";
  const options = [place, "--json", "--yes", "--config", values.config, "--command", statement];
  try {
    return JSON.parse(
      execFileSync("wrangler", ["d1", "execute", "DB", ...options], {
        encoding: "utf8",
        stdio: ["ignore", "pipe", "inherit"],
      }),
    );
  } catch (error) {
    const output = error instanceof Error && "stdout" in error ? String(error.stdout) : "";
    throw new Error(`cannot use the database. ${output}`.trim(), { cause: error });
  }
}

async function resetPassword(email: string | undefined): Promise<string> {
  const { PUBLIC_ORIGIN: origin } = unstable_readConfig({ config: values.config }).vars;
  if (typeof origin !== "string" || !origin) {
    throw new Error(`PUBLIC_ORIGIN is not set in ${values.config}`);
  }
  const filter = email ? ` WHERE email = lower(${quote(email.trim())})` : "";
  const [{ results }] = v.parse(Accounts, execute(`SELECT id, email FROM user${filter} LIMIT 2`));
  const account = chooseAccount(results, email);
  const { token, record } = await preparePasswordReset(account.id, new Date());
  const row = [
    quote(record.id),
    quote(record.identifier),
    quote(record.value),
    record.expiresAt.getTime(),
    record.createdAt.getTime(),
    record.updatedAt.getTime(),
  ];
  execute(
    `DELETE FROM verification WHERE value = ${quote(account.id)}; ` +
      "INSERT INTO verification (id, identifier, value, expires_at, created_at, updated_at) " +
      `VALUES (${row.join(", ")})`,
  );
  return describePasswordReset(account.email, new URL(origin).origin, token);
}

try {
  console.log(await resetPassword(positionals[0]));
} catch (error) {
  console.error(`dididesk: ${error instanceof Error ? error.message : "unknown error"}`);
  process.exitCode = 1;
}
