import { describeError } from "./errors.ts";
import { resetPassword } from "./reset-password.ts";
import { startServer } from "./server.ts";
import { readSettings } from "./settings.ts";

const SHUTDOWN_DEADLINE_MS = 8000;

function fail(error: unknown): never {
  console.error(`dididesk: ${describeError(error)}`);
  process.exit(1);
}

async function main() {
  const settings = readSettings(process.env);
  const [command, email] = process.argv.slice(2);
  if (command === "reset-password") {
    console.log(await resetPassword(settings, email));
    return;
  }
  if (command !== undefined) throw new Error(`"${command}" is not a command, try reset-password`);

  const server = await startServer(settings);
  const { routes, publicOrigin } = settings.configuration;
  console.log(
    `dididesk: listening on port ${server.port} for ${publicOrigin}, routes ${routes.join(", ")}`,
  );

  const shutDown = () => {
    const overdue = () => fail(new Error("shutdown took too long"));
    setTimeout(overdue, SHUTDOWN_DEADLINE_MS).unref();
    server.stop().then(() => process.exit(0), fail);
  };
  process.once("SIGTERM", shutDown);
  process.once("SIGINT", shutDown);
}

await main().catch(fail);
