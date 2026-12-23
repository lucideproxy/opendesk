import { mkdir, mkdtemp, readdir, readFile, rm } from "node:fs/promises";
import { join } from "node:path";
import { artifacts } from "./build.ts";
import { ManagedProcess } from "./process.ts";

export type InjectedEvent = {
  type: "move" | "move-by" | "button" | "wheel" | "key" | "text";
  x?: number;
  y?: number;
  dx?: number;
  dy?: number;
  button?: number;
  code?: string;
  down?: boolean;
  text?: string;
};

type Logged = { time: number; type: InjectedEvent["type"] | "close" } & Omit<InjectedEvent, "type">;

export type Host = {
  name: string;
  pairingCode: string;
  ready(): Promise<void>;
  statuses(): string[];
  recoveryCode(): Promise<string>;
  events(): Promise<InjectedEvent[]>;
  stop(): Promise<void>;
  crash(): Promise<void>;
  start(): Promise<void>;
  logs(): string;
  dispose(): Promise<void>;
};

const STARTUP_MS = 15_000;

async function readInputLog(folder: string): Promise<InjectedEvent[]> {
  let text: string;
  try {
    text = await readFile(join(folder, "input.jsonl"), "utf8");
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ENOENT") return [];
    throw error;
  }
  return text
    .split("\n")
    .slice(0, -1)
    .map((line) => JSON.parse(line) as Logged)
    .filter((logged): logged is Logged & InjectedEvent => logged.type !== "close")
    .map(({ time: _time, ...event }) => event);
}

export async function forgetPairing(folder: string): Promise<void> {
  const reset = new ManagedProcess({
    name: "host reset",
    command: artifacts().host,
    args: ["reset", "--config-dir", folder],
  });
  await reset.succeeded(10_000);
}

export async function forgetLeftoverPairings(): Promise<void> {
  const folders = await readdir(artifacts().hosts).catch(() => []);
  await Promise.all(folders.map((folder) => forgetPairing(join(artifacts().hosts, folder))));
}

export async function startHost(server: string): Promise<Host> {
  await mkdir(artifacts().hosts, { recursive: true });
  const folder = await mkdtemp(join(artifacts().hosts, "host-"));
  const name = "End to end host";
  const output: ManagedProcess[] = [];

  const launch = () => {
    const process = new ManagedProcess({
      name: "host",
      command: artifacts().host,
      args: [
        "run",
        ...["--server", server],
        ...["--config-dir", folder],
        ...["--source", "pattern"],
        ...["--input", "log"],
        ...["--name", name],
        "--headless",
      ],
    });
    output.push(process);
    return process;
  };
  const current = () => output.at(-1) as ManagedProcess;
  const logs = () => output.map((process) => process.logs()).join("\n--- restarted\n");
  const ready = async () => {
    await current().waitForLine(/^DIDIDESK_STATUS=ready$/, STARTUP_MS);
  };

  launch();
  const [, pairingCode = ""] = await current().started(/^DIDIDESK_PAIRING_CODE=(\S+)$/, STARTUP_MS);

  return {
    name,
    pairingCode,
    ready,
    logs,
    statuses: () =>
      current()
        .logs()
        .match(/(?<=^DIDIDESK_STATUS=)\S+/gm) ?? [],
    async recoveryCode() {
      const [, code = ""] = await current().waitForLine(
        /^DIDIDESK_RECOVERY_CODE=(\S+)$/,
        STARTUP_MS,
      );
      return code;
    },
    events: () => readInputLog(folder),
    stop: () => current().stop(),
    crash: () => current().kill(),
    async start() {
      launch();
      await ready();
    },
    async dispose() {
      await current().stop();
      await forgetPairing(folder);
      await rm(folder, { recursive: true, force: true });
    },
  };
}
