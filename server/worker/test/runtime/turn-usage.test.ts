import { expect, test, vi } from "vitest";
import { readTurnUsage } from "../../src/turn-usage.ts";

const settings = { accountId: "account-id", keyId: "turn-key", token: "test-token" };
const userHash = "viewer-hash";
const now = new Date("2026-01-01T00:03:59.999Z");
const range = { from: "2025-12-31T00:03:00.000Z", to: "2026-01-01T00:03:00.000Z" };
const dimensions = { keyId: settings.keyId, customIdentifier: userHash };
const sum = { ingressBytes: 8_500_000_001, egressBytes: 1234 };
const group = { dimensions, sum };

function usage(groups: unknown[]) {
  return { data: { viewer: { accounts: [{ callsTurnUsageAdaptiveGroups: groups }] } } };
}

test("queries a single TURN key and viewer over the last 1,440 complete minutes", async () => {
  const send = vi.fn<(url: string, init: RequestInit) => Promise<Response>>();
  send.mockResolvedValue(Response.json({ ...usage([group]), errors: null }));
  expect(await readTurnUsage(settings, userHash, now, send)).toEqual({ ...sum, ...range });
  expect(send).toHaveBeenCalledTimes(1);
  const call = send.mock.calls[0];
  if (!call) throw new Error("expected a request");
  const request = new Request(...call);
  expect(request.url).toBe("https://api.cloudflare.com/client/v4/graphql");
  expect(request.method).toBe("POST");
  expect(request.redirect).toBe("manual");
  expect(call[1].signal).toBeInstanceOf(AbortSignal);
  expect(request.headers.get("authorization")).toBe(`Bearer ${settings.token}`);
  expect(request.headers.get("content-type")).toBe("application/json");
  const body = await request.text();
  expect(body).not.toContain(settings.token);
  const { query, variables } = JSON.parse(body) as { query: string; variables: unknown };
  expect(variables).toEqual({
    accountId: settings.accountId,
    keyId: settings.keyId,
    userHash,
    ...range,
  });
  expect(query).toContain("accountTag: $accountId");
  expect(query).toContain("callsTurnUsageAdaptiveGroups");
  expect(query).toContain("keyId: $keyId");
  expect(query).toContain("customIdentifier: $userHash");
  expect(query).toContain("datetimeMinute_geq: $from");
  expect(query).toContain("datetimeMinute_lt: $to");
  expect(query).toContain("limit: 1");
  expect(query).toMatch(/dimensions\s*\{\s*keyId\s+customIdentifier\s*\}/);
  expect(query).toMatch(/sum\s*\{\s*ingressBytes\s+egressBytes\s*\}/);
});

test("an empty aggregate means zero when the account and query succeeded", async () => {
  const result = await readTurnUsage(settings, userHash, new Date(range.to), () =>
    Promise.resolve(Response.json(usage([]))),
  );
  expect(result).toEqual({ ...range, ingressBytes: 0, egressBytes: 0 });
});

test("partial, mismatched, or unsafe provider data is unavailable", async () => {
  for (const body of [
    { ...usage([group]), errors: [{ message: "partial result" }] },
    { data: { viewer: { accounts: [] } } },
    { data: { viewer: { accounts: [{}] } } },
    usage([group, group]),
    usage([null]),
    usage([{ dimensions: { ...dimensions, keyId: "other" }, sum }]),
    usage([{ dimensions: { ...dimensions, customIdentifier: "other" }, sum }]),
    usage([{ dimensions, sum: { ingressBytes: 1 } }]),
    ...[-1, 0.5, "2", null, Number.MAX_SAFE_INTEGER + 1].map((ingressBytes) =>
      usage([{ dimensions, sum: { ...sum, ingressBytes } }]),
    ),
  ]) {
    const send = () => Promise.resolve(Response.json(body));
    expect(await readTurnUsage(settings, userHash, now, send)).toBeNull();
  }
});

test("provider failures never surface credentials or become zero usage", async () => {
  for (const send of [
    () => Promise.reject(new Error(settings.token)),
    () => Promise.resolve(new Response(settings.token, { status: 429 })),
    () => Promise.resolve(new Response("invalid JSON")),
  ]) {
    expect(await readTurnUsage(settings, userHash, now, send)).toBeNull();
  }
});

test("never issues an unscoped request", async () => {
  const send = vi.fn<() => Promise<Response>>();
  for (const field of ["accountId", "keyId", "token"]) {
    expect(await readTurnUsage({ ...settings, [field]: " " }, userHash, now, send)).toBeNull();
  }
  expect(await readTurnUsage(settings, "", now, send)).toBeNull();
  expect(send).not.toHaveBeenCalled();
});
