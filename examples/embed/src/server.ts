import { fingerprint } from "@dididesk/client/server";
import { createApp } from "./app.ts";
import { readConfig } from "./config.ts";
import { openMachineStore } from "./machines/store.ts";
import { createSessions } from "./sessions.ts";
import { buildWebAssets } from "./web-assets.ts";

const config = await readConfig(process.env);
const app = createApp({
  config,
  machines: openMachineStore(config.databasePath),
  sessions: createSessions(),
  assets: await buildWebAssets(),
});

Bun.serve({ hostname: "localhost", port: config.port, fetch: app.fetch });

console.log(`Embed example on ${config.appOrigin}, using ${config.didiDeskOrigin}`);
const { publicKey } = config.projectKey;
console.log(`Project fingerprint ${await fingerprint(publicKey)}`);
