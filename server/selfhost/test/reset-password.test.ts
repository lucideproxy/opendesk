import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { rm } from "node:fs/promises";
import { join } from "node:path";
import { DASHBOARD_FIXTURE, temporaryFolder } from "./support/selfhost-server.ts";
import { launch, PUBLIC_ORIGIN, runCommand, type ServerProcess } from "./support/server-process.ts";

const EMAIL = "ada@example.com";
const FORGOTTEN = "forgotten-test-password";
const CHOSEN = "chosen-test-password";

let data: string;
let settings: Record<string, string>;
let server: ServerProcess;

beforeAll(async () => {
  data = await temporaryFolder();
  settings = {
    PUBLIC_ORIGIN,
    AUTH_SECRET: "process-test-secret-0123456789abcdef",
    DIDIDESK_DATABASE: join(data, "dididesk.sqlite"),
    DIDIDESK_DASHBOARD_DIR: DASHBOARD_FIXTURE,
  };
  server = await launch(settings);
});

afterAll(async () => {
  server.child.kill("SIGTERM");
  await server.child.exited;
  await rm(data, { recursive: true });
});

function call(path: string, body?: unknown, cookie = ""): Promise<Response> {
  return fetch(`${server.url}${path}`, {
    method: body === undefined ? "GET" : "POST",
    headers: { origin: PUBLIC_ORIGIN, "content-type": "application/json", cookie },
    ...(body !== undefined && { body: JSON.stringify(body) }),
  });
}

async function signIn(password: string): Promise<number> {
  return (await call("/api/auth/sign-in/email", { email: EMAIL, password })).status;
}

async function makeLink(...email: string[]): Promise<string> {
  const { code, output } = await runCommand(settings, ["reset-password", ...email]);
  expect(code).toBe(0);
  expect(output).toContain(EMAIL);
  const token = /^https:\/\/desk\.example\/reset-password#([\w-]{43})$/m.exec(output)?.[1];
  if (!token) throw new Error("the command printed no link");
  return token;
}

describe("reset-password", () => {
  test("says when there is nobody to reset", async () => {
    const { code, errors } = await runCommand(settings, ["reset-password"]);
    expect(code).toBe(1);
    expect(errors).toContain("dididesk: there is no account yet");
  });

  test("lets the owner choose a new password once and signs out every browser", async () => {
    const account = { name: "Ada", email: EMAIL, password: FORGOTTEN };
    const created = await call("/api/auth/sign-up/email", account);
    const cookie = created.headers.getSetCookie().join("; ").split(";")[0];
    expect((await call("/api/machines", undefined, cookie)).status).toBe(200);

    const replaced = await makeLink();
    const token = await makeLink(" Ada@Example.com ");
    const reset = (value: string) =>
      call("/api/auth/reset-password", { token: value, newPassword: CHOSEN });
    expect((await reset(replaced)).status).toBe(400);
    expect((await reset(token)).status).toBe(200);
    expect((await reset(token)).status).toBe(400);

    expect((await call("/api/machines", undefined, cookie)).status).toBe(401);
    expect(await signIn(FORGOTTEN)).toBe(401);
    expect(await signIn(CHOSEN)).toBe(200);
  });

  test("refuses an address without an account and unknown commands", async () => {
    const stranger = await runCommand(settings, ["reset-password", "eve@example.com"]);
    expect(stranger.errors).toContain("dididesk: no account uses eve@example.com");
    const unknown = await runCommand(settings, ["reset"]);
    expect(unknown.errors).toContain('dididesk: "reset" is not a command');
    expect([stranger.code, unknown.code]).toEqual([1, 1]);
  });
});
