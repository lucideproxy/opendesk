import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import type { ApiErrorCode } from "@opendesk/protocol";
import * as anywhere from "../../src/pairing/index.ts";
import { claimPairing } from "../../src/pairing/index.ts";
import { type ProjectIssuer, prepareProjectPairing } from "../../src/server/index.ts";
import { pairing } from "./support/fixtures.ts";

const PAIRING_ID = "pairing_0123456789AB";
const { machineId, hostKey, name, platform } = pairing.host;
const issuer = { key: pairing.claim.issuerKey, kind: "device" as const };

type Call = { path: string; authorization: string | null; body: unknown };

let calls: Call[];
let answers: Record<string, () => Response>;
let server: ReturnType<typeof Bun.serve>;

beforeEach(() => {
  calls = [];
  answers = {
    "/desk/api/pairings/lookup": () =>
      Response.json({ pairingId: PAIRING_ID, ...pairing.host, hostProof: pairing.hostProof }),
    [`/desk/api/pairings/${PAIRING_ID}/claim`]: () => Response.json({ machineId }),
  };
  server = Bun.serve({
    port: 0,
    hostname: "127.0.0.1",
    async fetch(request) {
      const { pathname } = new URL(request.url);
      calls.push({
        path: pathname,
        authorization: request.headers.get("authorization"),
        body: request.body ? await request.json() : null,
      });
      return answers[pathname]?.() ?? new Response("missing", { status: 404 });
    },
  });
});
afterEach(() => server.stop(true));

function claim(code = pairing.printed, authorization?: string) {
  return claimPairing({ serverUrl: new URL("/desk", server.url), code, issuer, authorization });
}

function refuse(code: ApiErrorCode, status: number) {
  return () => Response.json({ error: { code, message: "no" } }, { status });
}

test("claims with the shared vectors and returns the proven host", async () => {
  expect(await claim()).toMatchObject({ machineId, hostKey, name, platform });
  expect(calls).toEqual([
    {
      path: "/desk/api/pairings/lookup",
      authorization: null,
      body: { lookup: pairing.code.lookup },
    },
    {
      path: `/desk/api/pairings/${PAIRING_ID}/claim`,
      authorization: null,
      body: {
        issuerKey: issuer.key,
        issuerKind: issuer.kind,
        claimProof: pairing.claimProof,
      },
    },
  ]);
});

test("a device with an expected account refuses an older unbound server", async () => {
  const options = {
    serverUrl: new URL("/desk", server.url),
    code: pairing.printed,
    issuer,
    userId: "A",
  };
  await expect(claimPairing(options)).rejects.toMatchObject({ code: "server-outdated" });
  expect(calls).toHaveLength(1);
  answers["/desk/api/pairings/lookup"] = () =>
    Response.json({
      userId: "B",
      pairingId: PAIRING_ID,
      ...pairing.host,
      hostProof: pairing.hostProof,
    });
  await expect(claimPairing(options)).rejects.toMatchObject({ code: "unauthorized" });
  expect(calls).toHaveLength(2);
});

test("accepts every way of typing the code", async () => {
  for (const typed of pairing.typed) expect((await claim(typed)).hostKey).toBe(hostKey);
});

test("never sends the secret part of the code", async () => {
  await claim();
  expect(JSON.stringify(calls)).not.toContain(pairing.code.secret);
});

test("sends the authorization of a backend on both calls", async () => {
  await claim(pairing.printed, "Bearer project-token");
  expect(calls.map(({ authorization }) => authorization)).toEqual([
    "Bearer project-token",
    "Bearer project-token",
  ]);
});

test("stops before claiming when the server swaps the host key", async () => {
  answers["/desk/api/pairings/lookup"] = () =>
    Response.json({
      pairingId: PAIRING_ID,
      ...pairing.host,
      hostKey: issuer.key,
      hostProof: pairing.hostProof,
    });
  await expect(claim()).rejects.toMatchObject({ code: "proof-failed" });
  expect(calls.map(({ path }) => path)).not.toContain(`/desk/api/pairings/${PAIRING_ID}/claim`);
});

test("rejects an incomplete code without calling the server", async () => {
  await expect(claim("ABCDE-01234")).rejects.toMatchObject({ code: "invalid-code" });
  expect(calls).toEqual([]);
});

const refusals = [
  ["not-found", 404, "pairing-not-found"],
  ["expired", 410, "pairing-expired"],
  ["conflict", 409, "pairing-claimed"],
  ["unauthorized", 401, "unauthorized"],
  ["rate-limited", 429, "rate-limited"],
] as const;
for (const [code, status, expected] of refusals) {
  test(`reports ${code} as ${expected}`, async () => {
    answers["/desk/api/pairings/lookup"] = refuse(code, status);
    await expect(claim()).rejects.toMatchObject({ name: "OpenDeskError", code: expected });
  });
}

test("says that someone else used the code when the claim comes too late", async () => {
  answers[`/desk/api/pairings/${PAIRING_ID}/claim`] = refuse("conflict", 409);
  const failure = claim();
  await expect(failure).rejects.toMatchObject({ code: "pairing-claimed" });
  await expect(failure).rejects.toThrow(/someone else.*remove their access.*pair again/i);
});

describe("a claim whose answer is lost", () => {
  const listed = { id: machineId, hostKey, name, platform, online: false, lastSeenAt: null };

  beforeEach(() => {
    answers[`/desk/api/pairings/${PAIRING_ID}/claim`] = () => new Response("", { status: 502 });
  });

  test("counts when the server lists the computer for the caller", async () => {
    answers["/desk/api/machines"] = () => Response.json([listed]);
    const claimed = await claim(pairing.printed, "Bearer project-token");
    expect(claimed).toMatchObject({ machineId, hostKey, name, platform });
    expect(calls.at(-1)).toEqual({
      path: "/desk/api/machines",
      authorization: "Bearer project-token",
      body: null,
    });
  });

  test("fails when the server does not list that computer", async () => {
    for (const machines of [[], [{ ...listed, hostKey: issuer.key }], "nonsense"]) {
      answers["/desk/api/machines"] = () => Response.json(machines);
      await expect(claim()).rejects.toMatchObject({ code: "server-error" });
    }
  });
});

test("reports answers that are not from an OpenDesk server", async () => {
  answers["/desk/api/pairings/lookup"] = () => new Response("<html>", { status: 502 });
  await expect(claim()).rejects.toMatchObject({ code: "server-error" });
  answers["/desk/api/pairings/lookup"] = () => Response.json({ hello: true });
  await expect(claim()).rejects.toMatchObject({ code: "server-error" });
});

test("reports a server that cannot be reached", async () => {
  const url = server.url.href;
  await server.stop(true);
  await expect(
    claimPairing({ serverUrl: url, code: pairing.printed, issuer }),
  ).rejects.toMatchObject({ code: "server-unreachable" });
});

describe("a prepared project pairing", () => {
  const authorization = "Bearer ada.project.token";
  const project = { key: pairing.claim.issuerKey, kind: "project" as const };
  const claimPath = `/desk/api/pairings/${PAIRING_ID}/claim`;

  function prepare(input = pairing.printed, signal?: AbortSignal) {
    return prepareProjectPairing(new URL("/desk", server.url), authorization, input, signal);
  }

  test("shows the proven computer and claims it only when told to", async () => {
    const pending = await prepare();
    expect(pending.machine).toMatchObject({ machineId, hostKey, name, platform });
    expect(calls.map(({ path }) => path)).toEqual(["/desk/api/pairings/lookup"]);
    expect(await pending.claim(project)).toMatchObject({ machineId, hostKey, name, platform });
    expect(calls.map(({ path }) => path)).toEqual(["/desk/api/pairings/lookup", claimPath]);
    expect(calls.map((call) => call.authorization)).toEqual([authorization, authorization]);
    expect(calls[1]?.body).toMatchObject({ issuerKey: project.key, issuerKind: "project" });
    expect(JSON.stringify(calls.map(({ body }) => body))).not.toContain(pairing.code.secret);
  });

  test("exposes neither the credential nor the code", async () => {
    const pending = await prepare();
    expect(Object.keys(pending)).toEqual(["machine", "claim"]);
    expect(JSON.parse(JSON.stringify(pending))).toEqual({
      machine: { machineId, hostKey, name, platform },
    });
    expect(Object.isFrozen(pending.machine)).toBe(true);
  });

  test("is only exported for backends", () => {
    expect(anywhere).not.toHaveProperty("prepareProjectPairing");
  });

  test("needs a project token instead of falling back to cookies", async () => {
    for (const refused of ["", "Bearer ", "a.b.c", "Basic YTpi", "Bearer a.b.c\r\nx: y"]) {
      const failure = prepareProjectPairing(server.url, refused, pairing.printed);
      await expect(failure).rejects.toMatchObject({ code: "invalid-options" });
    }
    expect(calls).toEqual([]);
  });

  test("refuses incomplete codes and account sign-in links without a request", async () => {
    const fragment = `#login=${pairing.code.lookup}.${"A".repeat(43)}`;
    for (const input of ["", "ABCDE-01234", fragment, `https://desk.example.com/add${fragment}`]) {
      await expect(prepare(input)).rejects.toMatchObject({ code: "invalid-code" });
    }
    expect(calls).toEqual([]);
  });

  test("refuses a device key without a claim", async () => {
    const pending = await prepare();
    const device = issuer as unknown as ProjectIssuer;
    await expect(pending.claim(device)).rejects.toMatchObject({ code: "invalid-options" });
    expect(calls).toHaveLength(1);
  });

  test("returns nothing to approve when the server swaps the host key", async () => {
    answers["/desk/api/pairings/lookup"] = () =>
      Response.json({
        pairingId: PAIRING_ID,
        ...pairing.host,
        hostKey: issuer.key,
        hostProof: pairing.hostProof,
      });
    await expect(prepare()).rejects.toMatchObject({ code: "proof-failed" });
    expect(calls).toHaveLength(1);
  });

  test("claims on the server it previewed even when the URL object changes", async () => {
    const url = new URL("/desk", server.url);
    const pending = await prepareProjectPairing(url, authorization, pairing.printed);
    url.pathname = "/elsewhere";
    await pending.claim(project);
    expect(calls.at(-1)?.path).toBe(claimPath);
  });

  test("cancels the preview and the claim separately", async () => {
    const cancelled = AbortSignal.abort(new Error("left the page"));
    await expect(prepare(pairing.printed, cancelled)).rejects.toThrow("left the page");
    expect(calls).toEqual([]);

    const preview = new AbortController();
    const pending = await prepare(pairing.printed, preview.signal);
    preview.abort();
    await expect(pending.claim(project, cancelled)).rejects.toThrow("left the page");
    expect(calls).toHaveLength(1);
    expect(await pending.claim(project)).toMatchObject({ machineId, hostKey });
  });
});
