import { beforeEach, describe, expect, test } from "bun:test";
import { type AccountClientOptions, createAccountClient } from "../../src/account/index.ts";
import { identities } from "./support/fixtures.ts";

const SERVER = "https://desk.example.com/office";
const MACHINE_ID = "machine_0123456789AB";
const CREDENTIALS = { email: "ada@example.com", password: "correct horse battery staple" };
const user = { id: "user-1", name: "Ada", email: CREDENTIALS.email };
const machine = {
  id: MACHINE_ID,
  name: "Studio Mac",
  platform: "macos" as const,
  hostKey: identities.host.publicKey,
  online: true,
  lastSeenAt: null,
};

type Call = { method: string | undefined; url: string; body: unknown; expectedUser?: string };

let calls: Call[];
let answer: (url: URL, init: RequestInit) => Response | Promise<Response>;

beforeEach(() => {
  calls = [];
  answer = () => Response.json({ user });
});

function client(options: Partial<AccountClientOptions> = {}) {
  return createAccountClient({
    serverUrl: SERVER,
    label: "Wall display",
    fetch: async (url, init) => {
      const body: unknown = typeof init.body === "string" ? JSON.parse(init.body) : null;
      const expectedUser = new Headers(init.headers).get("x-opendesk-expected-user");
      calls.push({
        method: init.method,
        url: url.href,
        body,
        ...(expectedUser !== null && { expectedUser }),
      });
      return answer(url, init);
    },
    ...options,
  });
}

function refuse(status: number, body: unknown) {
  return () => Response.json(body, { status });
}

test("sends every request through the given fetch, below the server's path", async () => {
  const account = await client().signIn(CREDENTIALS);
  expect(account.user).toEqual(user);
  answer = () => Response.json([machine]);
  expect(await account.listMachines()).toMatchObject([machine]);
  answer = () => Response.json({ ...machine, name: "Desk" });
  expect((await account.renameMachine(MACHINE_ID, "Desk")).name).toBe("Desk");
  answer = () => new Response(null, { status: 204 });
  await account.endSessions(MACHINE_ID);
  await account.removeMachine(MACHINE_ID);
  answer = () => Response.json({ success: true });
  await account.signOut();

  const expectedUser = user.id;
  expect(calls).toEqual([
    { method: "POST", url: `${SERVER}/api/auth/sign-in/email`, body: CREDENTIALS },
    { method: "GET", url: `${SERVER}/api/machines`, body: null, expectedUser },
    {
      method: "PATCH",
      url: `${SERVER}/api/machines/${MACHINE_ID}`,
      body: { name: "Desk" },
      expectedUser,
    },
    {
      method: "DELETE",
      url: `${SERVER}/api/machines/${MACHINE_ID}/sessions`,
      body: null,
      expectedUser,
    },
    { method: "DELETE", url: `${SERVER}/api/machines/${MACHINE_ID}`, body: null, expectedUser },
    { method: "POST", url: `${SERVER}/api/auth/sign-out`, body: {}, expectedUser },
  ]);
});

test("answers null when nobody is signed in", async () => {
  answer = () => Response.json(null);
  expect(await client().getAccount()).toBeNull();
});

test("stops using an account once it has signed out", async () => {
  const account = await client().signIn(CREDENTIALS);
  answer = () => Response.json({ success: true });
  await account.signOut();
  const before = calls.length;
  for (const attempt of [
    () => account.listMachines(),
    () => account.removeMachine(MACHINE_ID),
    () => account.registerBrowser(),
  ]) {
    await expect(attempt()).rejects.toMatchObject({ code: "unauthorized" });
  }
  expect(calls).toHaveLength(before);
});

test("keeps an account usable when signing out fails", async () => {
  const account = await client().signIn(CREDENTIALS);
  answer = refuse(500, { error: { code: "internal", message: "no" } });
  await expect(account.signOut()).rejects.toMatchObject({ code: "server-error" });
  answer = () => Response.json([]);
  expect(await account.listMachines()).toEqual([]);
});

describe("refusals", () => {
  const refusals = [
    [401, { code: "INVALID_EMAIL_OR_PASSWORD", message: "no" }, "invalid-credentials"],
    [403, { code: "EMAIL_NOT_VERIFIED", message: "no" }, "email-unconfirmed"],
    [400, { code: "INVALID_EMAIL", message: "no" }, "invalid-request"],
    [403, { error: { code: "forbidden", message: "no" } }, "forbidden"],
    [404, { error: { code: "not-found", message: "no" } }, "not-found"],
    [429, { error: { code: "rate-limited", message: "no" } }, "rate-limited"],
    [500, null, "server-error"],
  ] as const;
  for (const [status, body, code] of refusals) {
    test(`reports ${status} ${JSON.stringify(body)} as ${code}`, async () => {
      answer = refuse(status, body);
      await expect(client().signIn(CREDENTIALS)).rejects.toMatchObject({
        name: "OpenDeskError",
        code,
      });
    });
  }

  test("reports answers that are not from an OpenDesk server", async () => {
    for (const reply of [new Response("<html>"), Response.json({ hello: true })]) {
      answer = () => reply;
      await expect(client().getAccount()).rejects.toMatchObject({ code: "server-error" });
    }
  });

  test("reports a server that cannot be reached and keeps the cause", async () => {
    const cause = new TypeError("offline");
    answer = () => Promise.reject(cause);
    await expect(client().getServerConfig()).rejects.toMatchObject({
      code: "server-unreachable",
      cause,
    });
  });
});

describe("aborting", () => {
  test("rejects with the reason of the signal and not as an unreachable server", async () => {
    const controller = new AbortController();
    const reason = new Error("the page closed");
    answer = (_url, { signal }) =>
      new Promise((_resolve, reject) => {
        signal?.addEventListener("abort", () => reject(new TypeError("aborted")));
      });
    const waiting = client().signIn(CREDENTIALS, { signal: controller.signal });
    controller.abort(reason);
    await expect(waiting).rejects.toBe(reason);
  });

  test("sends nothing when the signal was already aborted", async () => {
    const reason = new Error("too late");
    const signal = AbortSignal.abort(reason);
    await expect(client().getAccount({ signal })).rejects.toBe(reason);
    expect(calls).toEqual([]);
  });
});

test("refuses options that cannot work", async () => {
  for (const options of [{ serverUrl: "desk.example.com" }, { label: "" }]) {
    expect(() => client(options)).toThrow(expect.objectContaining({ code: "invalid-options" }));
  }
  const account = await client().signIn(CREDENTIALS);
  await expect(account.removeMachine("..")).rejects.toMatchObject({ code: "invalid-options" });
  expect(calls).toHaveLength(1);
});

test("a Turnstile proof is sent on the sign-in request only", async () => {
  const proofs: (string | null)[] = [];
  answer = (_url, init) => {
    proofs.push(new Headers(init.headers).get("x-opendesk-turnstile"));
    return Response.json({ user });
  };
  const connection = client();
  await connection.signIn({ ...CREDENTIALS, turnstileToken: "proof" });
  await connection.signIn(CREDENTIALS);
  expect(proofs).toEqual(["proof", null]);
  expect(calls[0]?.body).toEqual(CREDENTIALS);
});
