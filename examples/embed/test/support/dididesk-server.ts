import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { randomId, type SigningKey, signKeyProof } from "@dididesk/grants";

const ENTRY = fileURLToPath(new URL("../../../../server/selfhost/src/index.ts", import.meta.url));
const START_TIMEOUT_MS = 10_000;

export type Dididesk = {
  origin: string;
  registerProject: (projectKey: SigningKey) => Promise<void>;
  stop: () => Promise<void>;
};

async function freePort(): Promise<number> {
  const probe = Bun.serve({ port: 0, fetch: () => new Response() });
  const { port } = probe;
  await probe.stop(true);
  if (port === undefined) throw new Error("no free port");
  return port;
}

async function waitUntilHealthy(origin: string, exited: () => boolean): Promise<void> {
  const deadline = Date.now() + START_TIMEOUT_MS;
  while (Date.now() < deadline) {
    if (exited()) break;
    const response = await fetch(`${origin}/api/health`).catch(() => null);
    if (response?.ok) return;
    await Bun.sleep(50);
  }
  throw new Error("the Dididesk server did not start");
}

async function post(url: string, origin: string, body: object, cookie = ""): Promise<Response> {
  const response = await fetch(url, {
    method: "POST",
    headers: { origin, cookie, "content-type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) throw new Error(`${url} answered ${response.status}`);
  return response;
}

async function signUpOwner(origin: string): Promise<string> {
  const account = {
    name: "Site owner",
    email: `${randomId().toLowerCase()}@example.com`,
    password: randomId(),
  };
  const signedUp = await post(`${origin}/api/auth/sign-up/email`, origin, account);
  return signedUp.headers
    .getSetCookie()
    .map((line) => line.split(";")[0])
    .join("; ");
}

export async function startDididesk(): Promise<Dididesk> {
  const folder = await mkdtemp(join(tmpdir(), "dididesk-embed-"));
  await writeFile(join(folder, "index.html"), "<!doctype html>");
  const port = await freePort();
  const origin = `http://127.0.0.1:${port}`;
  const server = Bun.spawn([process.execPath, ENTRY], {
    cwd: folder,
    env: {
      PATH: process.env["PATH"] ?? "",
      HOST: "127.0.0.1",
      PORT: String(port),
      PUBLIC_ORIGIN: origin,
      AUTH_SECRET: randomId() + randomId(),
      DIDIDESK_ROUTES: "direct",
      DIDIDESK_DATABASE: join(folder, "dididesk.sqlite"),
      DIDIDESK_DASHBOARD_DIR: folder,
    },
    stdout: "ignore",
    stderr: "inherit",
  });
  const stop = async () => {
    server.kill();
    await server.exited;
    await rm(folder, { recursive: true, force: true });
  };
  try {
    await waitUntilHealthy(origin, () => server.exitCode !== null);
    const cookie = await signUpOwner(origin);
    const registerProject = async (projectKey: SigningKey) => {
      const project = { proof: await signKeyProof(projectKey, origin), name: "Example" };
      await post(`${origin}/api/projects`, origin, project, cookie);
    };
    return { origin, stop, registerProject };
  } catch (error) {
    await stop();
    throw error;
  }
}
