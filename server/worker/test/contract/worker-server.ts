import { fileURLToPath } from "node:url";
import type { StartServer } from "@dididesk/server/contract";
import { createTestHarness } from "wrangler";
import { readWorkerConfig, workerRoot } from "./worker-config.ts";

const migrations = new URL("../core/drizzle", workerRoot);
const dashboard = new URL("../core/test/contract/dashboard", workerRoot);

export const startWorkerServer: StartServer = async (environment) => {
  const { env: _, secrets: __, $schema: ___, ...config } = readWorkerConfig();
  const harness = createTestHarness({
    root: fileURLToPath(workerRoot),
    workers: [
      {
        config: {
          ...config,
          main: fileURLToPath(new URL("src/index.ts", workerRoot)),
          assets: { ...config.assets, directory: fileURLToPath(dashboard) },
          d1_databases: (config.d1_databases ?? []).map((database) => ({
            ...database,
            migrations_dir: fileURLToPath(migrations),
          })),
          vars: { ...config.vars, ...environment },
        },
      },
    ],
  });
  const { url } = await harness.listen();
  await harness.getWorker().applyD1Migrations("DB");
  return {
    baseUrl: url.href,
    clientHeaders: (address) => ({ "cf-connecting-ip": address }),
    stop: () => harness.close(),
  };
};
