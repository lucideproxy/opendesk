import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import { repository } from "./build.ts";
import { redirectModule } from "./fake-cloudflare.ts";
import { ManagedProcess } from "./process.ts";
import type { RunningServer, ServerLaunch } from "./server.ts";

export async function startSelfhost(launch: ServerLaunch): Promise<RunningServer> {
  const { directory, port, environment, dashboard, cloudflareApi } = launch;
  const preload: string[] = [];
  if (cloudflareApi) {
    const redirect = join(directory, "redirect-cloudflare.ts");
    await writeFile(redirect, redirectModule(cloudflareApi));
    preload.push("--preload", redirect);
  }
  const server = new ManagedProcess({
    name: "selfhost",
    command: "bun",
    args: [...preload, "src/index.ts"],
    cwd: join(repository, "server/selfhost"),
    env: {
      ...environment,
      HOST: "127.0.0.1",
      PORT: String(port),
      DIDIDESK_DATABASE: join(directory, "dididesk.sqlite"),
      DIDIDESK_DASHBOARD_DIR: dashboard,
    },
  });
  await server.started(/listening on port \d+/, 15_000);
  return {
    origin: environment.PUBLIC_ORIGIN as string,
    logs: () => server.logs(),
    stop: () => server.stop(),
  };
}
