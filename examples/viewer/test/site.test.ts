import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { serveSite } from "../src/site.ts";
import { buildWebAssets } from "../src/web-assets.ts";

type Forwarded = {
  path: string;
  origin: string | null;
  cookie: string | null;
  expected: string | null;
  body: string;
};

let forwarded: Forwarded[];
let openDesk: ReturnType<typeof Bun.serve>;
let site: ReturnType<typeof serveSite>;

beforeAll(async () => {
  forwarded = [];
  openDesk = Bun.serve({
    hostname: "localhost",
    port: 0,
    async fetch(request) {
      const { pathname, search } = new URL(request.url);
      forwarded.push({
        path: `${pathname}${search}`,
        origin: request.headers.get("origin"),
        cookie: request.headers.get("cookie"),
        expected: request.headers.get("x-opendesk-expected-user"),
        body: await request.text(),
      });
      const headers = new Headers();
      headers.append("set-cookie", "better-auth.session_token=1; HttpOnly");
      headers.append("set-cookie", "cache=2; HttpOnly");
      return Response.json({ user: null }, { status: 201, headers });
    },
  });
  const { origin } = openDesk.url;
  site = serveSite(origin, await buildWebAssets(origin), 0);
});

afterAll(async () => {
  await site.stop(true);
  await openDesk.stop(true);
});

function signIn(origin: string, saved = ""): Promise<Response> {
  return fetch(new URL("/api/auth/sign-in/email", site.url), {
    method: "POST",
    headers: {
      origin,
      cookie: `embed=0; better-auth.session_token=unrelated; ${saved}`,
      "x-opendesk-expected-user": "alice",
      "content-type": "application/json",
    },
    body: "{}",
  });
}

describe("the site", () => {
  test("serves the page, and a script that knows the server", async () => {
    const [page, script, missing] = await Promise.all(
      ["/", "/main.js", "/other"].map((path) => fetch(new URL(path, site.url))),
    );
    expect(await page?.text()).toContain(`src="./main.js"`);
    expect(page?.headers.get("content-security-policy")).toContain(
      `connect-src 'self' ws://${openDesk.url.host};`,
    );
    const text = await script?.text();
    expect(text).toContain(openDesk.url.origin);
    expect(text).not.toContain("process.env");
    expect(missing?.status).toBe(404);
  });

  test("serves account setup at the host sign-in path", async () => {
    const reply = await fetch(new URL("/add", site.url));
    expect(reply.status).toBe(200);
    expect(await reply.text()).toContain('id="approve"');
  });

  test("passes account requests on as the server's own origin", async () => {
    const response = await signIn(site.url.origin);
    expect(response.status).toBe(201);
    const cookies = response.headers.getSetCookie();
    expect(cookies).toHaveLength(1);
    expect(cookies[0]).toMatch(/^opendesk-[a-f0-9]+-better-auth\.session_token=1; HttpOnly$/);
    expect(forwarded.at(-1)).toEqual({
      path: "/api/auth/sign-in/email",
      origin: openDesk.url.origin,
      cookie: null,
      expected: "alice",
      body: "{}",
    });
    await signIn(site.url.origin, cookies[0]?.split(";")[0]);
    expect(forwarded.at(-1)?.cookie).toBe("better-auth.session_token=1");
    await signIn(site.url.origin, "opendesk-another-better-auth.session_token=elsewhere");
    expect(forwarded.at(-1)?.cookie).toBeNull();
  });

  test("refuses to pass on what another site asks for", async () => {
    const before = forwarded.length;
    expect((await signIn("https://elsewhere.example")).status).toBe(403);
    expect(forwarded).toHaveLength(before);
  });
});
