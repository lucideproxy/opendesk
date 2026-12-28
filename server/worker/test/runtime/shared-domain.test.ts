import { env } from "cloudflare:workers";
import { expect, test } from "vitest";
import worker from "../../src/index.ts";
import { incoming } from "./registry.ts";

const ORIGIN = "https://opendesk.example";
const SITE = { fetch: () => Promise.resolve(new Response("landing page")) } as unknown as Fetcher;

async function open(url: string, bindings: { SITE?: Fetcher }) {
  const response = await worker.fetch(incoming(url), { ...env, ...bindings });
  return { response, body: await response.text() };
}

test("the landing page gets the front page and its files, the dashboard everything else", async () => {
  const ofSite = ["/", "/?from=chat", "/favicon.svg", "/og.png", "/site/index.css", "/robots.txt"];
  for (const path of ofSite) {
    expect((await open(`${ORIGIN}${path}`, { SITE })).body, path).toBe("landing page");
  }
  for (const path of ["/machines", "/pair", "/settings", "/reset-password"]) {
    const { response, body } = await open(`${ORIGIN}${path}`, { SITE });
    expect(body, path).toMatch(/<!doctype html>/i);
    expect(response.headers.get("content-security-policy")).toContain("default-src 'none'");
  }
  expect((await open(`${ORIGIN}/api/health`, { SITE })).body).toContain("ok");
});

test("without a landing page the dashboard answers at the front page", async () => {
  expect((await open(`${ORIGIN}/`, {})).body).toMatch(/<!doctype html>/i);
});

test("the workers.dev address sends people to the real one and leaves the api alone", async () => {
  const old = "https://opendesk.someone.workers.dev";
  const { response } = await open(`${old}/pair?x=1`, { SITE });
  expect(response.status).toBe(308);
  expect(response.headers.get("location")).toBe(`${ORIGIN}/pair?x=1`);
  expect((await open(`${old}/api/health`, { SITE })).response.status).toBe(200);
});

test("plain http moves to https before anything is served", async () => {
  for (const path of ["/", "/machines", "/api/config"]) {
    const { response } = await open(`http://opendesk.example${path}`, { SITE });
    expect(response.status, path).toBe(308);
    expect(response.headers.get("location")).toBe(`${ORIGIN}${path}`);
  }
});
