import { afterAll, describe, expect, test } from "bun:test";
import { Database } from "bun:sqlite";
import { rm } from "node:fs/promises";
import { join } from "node:path";
import { randomChallenge, randomId } from "@dididesk/grants";
import { signalingProtocols } from "@dididesk/protocol";
import { pairMachine } from "./support/paired-machine.ts";
import { DASHBOARD_FIXTURE, temporaryFolder } from "./support/selfhost-server.ts";
import { launch, PUBLIC_ORIGIN, type ServerProcess } from "./support/server-process.ts";

const folders: string[] = [];
const processes: ServerProcess[] = [];

afterAll(async () => {
  for (const { child } of processes) child.kill("SIGKILL");
  await Promise.all(folders.map((folder) => rm(folder, { recursive: true })));
});

async function environment(extra: Record<string, string> = {}) {
  const data = await temporaryFolder();
  folders.push(data);
  return {
    PUBLIC_ORIGIN,
    AUTH_SECRET: "process-test-secret-0123456789abcdef",
    DIDIDESK_DATABASE: join(data, "dididesk.sqlite"),
    DIDIDESK_DASHBOARD_DIR: DASHBOARD_FIXTURE,
    ...extra,
  };
}

async function start(settings: Record<string, string>): Promise<ServerProcess> {
  const running = await launch(settings);
  processes.push(running);
  return running;
}

async function statusesFor(
  settings: Record<string, string>,
  forwardedFor: (attempt: number) => string,
): Promise<number[]> {
  const running = await start(await environment(settings));
  const statuses: number[] = [];
  for (let attempt = 0; attempt < 12; attempt += 1) {
    const response = await fetch(`${running.url}/api/auth/sign-in/email`, {
      method: "POST",
      headers: {
        origin: PUBLIC_ORIGIN,
        "content-type": "application/json",
        "x-forwarded-for": forwardedFor(attempt),
      },
      body: JSON.stringify({ email: "a@example.com", password: "wrong password" }),
    });
    statuses.push(response.status);
  }
  return statuses;
}

const ownAddress = (attempt: number) => `203.0.113.${attempt}`;
const forgedBeforeProxyEntry = (attempt: number) => `198.51.100.${attempt}, 203.0.113.9`;

describe("server process", () => {
  test("says which setting stopped it from starting", async () => {
    const settings = await environment({ DIDIDESK_ROUTES: "coturn" });
    await expect(launch(settings)).rejects.toThrow(
      "dididesk: DIDIDESK_ROUTES lists coturn, but COTURN_URLS and COTURN_SECRET is not set",
    );
  });

  test("closes sockets and exits cleanly on SIGTERM, then keeps its data", async () => {
    const settings = await environment();
    const first = await start(settings);
    const owner = await pairMachine(first.url);

    const socket = new WebSocket(
      `${first.url.replace("http", "ws")}/api/signal/${owner.machineId}?role=host`,
      signalingProtocols(await owner.hostToken()),
    );
    const closed = new Promise<number>((resolve) => {
      socket.addEventListener("close", (event) => resolve(event.code));
    });
    await new Promise((resolve) => socket.addEventListener("message", resolve, { once: true }));

    first.child.kill("SIGTERM");
    expect(await closed).toBe(1001);
    expect(await first.child.exited).toBe(0);

    const second = await start(settings);
    const [machine] = await owner.machines(second.url);
    expect(machine).toMatchObject({ id: owner.machineId, online: false });
    expect(machine?.lastSeenAt).toBeNumber();
    second.child.kill("SIGINT");
    expect(await second.child.exited).toBe(0);
  }, 30_000);

  test("gives up a live relay session before it exits", async () => {
    const settings = await environment({
      COTURN_URLS: "turn:turn.desk.example:3478",
      COTURN_SECRET: "shared",
    });
    const running = await start(settings);
    const owner = await pairMachine(running.url);
    const open = (role: string, token: string) => {
      const socket = new WebSocket(
        `${running.url.replace("http", "ws")}/api/signal/${owner.machineId}?role=${role}`,
        signalingProtocols(token),
      );
      const next = () =>
        new Promise<string>((resolve) => {
          socket.addEventListener("message", (event) => resolve(String(event.data)), {
            once: true,
          });
        });
      return { socket, next };
    };
    const host = open("host", await owner.hostToken());
    await host.next();
    const grant = await owner.grant();
    const viewer = open("viewer", grant);
    await viewer.next();
    viewer.socket.send(
      JSON.stringify({
        type: "session.request",
        sessionId: randomId(),
        attempt: 1,
        route: "coturn",
        grant,
        challenge: randomChallenge(),
        video: { codecs: ["h264-high"], maxWidth: 1280, maxHeight: 720, maxFps: 30 },
      }),
    );
    expect(await viewer.next()).toContain("session.ice");

    running.child.kill("SIGTERM");
    expect(await running.child.exited).toBe(0);
    expect(await new Response(running.child.stderr).text()).toBe("");
    const database = new Database(settings.DIDIDESK_DATABASE, { readonly: true });
    expect(database.query("SELECT count(*) AS remaining FROM relay_leases").get()).toEqual({
      remaining: 0,
    });
    database.close();
  }, 30_000);

  test("keeps the database in write-ahead mode", async () => {
    const settings = await environment();
    const running = await start(settings);
    running.child.kill("SIGTERM");
    await running.child.exited;
    const database = new Database(settings.DIDIDESK_DATABASE, { readonly: true });
    expect(database.query("PRAGMA journal_mode").get()).toEqual({ journal_mode: "wal" });
    database.close();
  });

  test("counts a client once however it forges the header without a trusted proxy", async () => {
    for (const settings of [{}, { DIDIDESK_TRUSTED_PROXIES: "172.30.57.2" }]) {
      expect(await statusesFor(settings, ownAddress)).toContain(429);
    }
  });

  test("counts a client once however it forges the header through the proxy", async () => {
    const settings = { DIDIDESK_TRUSTED_PROXIES: "127.0.0.1" };
    expect(await statusesFor(settings, forgedBeforeProxyEntry)).toContain(429);
  });

  test("tells clients apart by the address the proxy reports", async () => {
    const settings = { DIDIDESK_TRUSTED_PROXIES: "127.0.0.1" };
    expect(await statusesFor(settings, ownAddress)).not.toContain(429);
  });
});
