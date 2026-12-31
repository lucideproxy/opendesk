import { env } from "cloudflare:workers";
import { signHostToken } from "@opendesk/grants";
import { signalingProtocols } from "@opendesk/protocol";
import { expect, test } from "vitest";
import worker from "../../src/index.ts";
import { incoming, migrateDatabase, registerMachine } from "./registry.ts";

const ORIGIN = "https://opendesk.example";
const SITE = {
  fetch: (request: Request) => Promise.resolve(new Response(request.url)),
} as unknown as Fetcher;
const DOCS_PATHS = [
  "/docs",
  "/docs/",
  "/docs/getting-started",
  "/docs/getting-started/",
  "/docs/getting-started.md",
  "/docs/index.md",
  "/docs/search.json",
  "/llms.txt",
  "/llms-full.txt",
];

async function open(url: string, bindings: { SITE?: Fetcher }) {
  const response = await worker.fetch(incoming(url), { ...env, ...bindings });
  return { response, body: await response.text() };
}

test("the site receives the homepage, assets and documentation with their queries intact", async () => {
  for (const path of [
    "/",
    "/?from=chat",
    "/favicon.svg",
    "/og.png",
    "/download",
    "/download/",
    "/updates.json",
    "/site/index.css",
    "/robots.txt",
    "/sitemap.xml",
    ...DOCS_PATHS,
    "/docs/ipv6?from=search",
  ]) {
    const url = `${ORIGIN}${path}`;
    expect((await open(url, { SITE })).body, path).toBe(url);
  }
});

test("the dashboard keeps its pages, assets and paths outside the docs routes", async () => {
  for (const path of [
    "/machines",
    "/pair",
    "/settings",
    "/reset-password",
    "/docs-other",
    "/docs//",
    "/docs/.md",
    "/docs/-guide",
    "/docs/getting--started",
    "/docs/Guide",
    "/docs/guide/install",
    "/docs/guide%2Finstall",
    "/docs/guide.html",
    "/docs/guide.md/",
    "/docs/other.json",
    "/docs/search.json/",
    "/llms.txt/",
    "/llms-other.txt",
  ]) {
    const { response, body } = await open(`${ORIGIN}${path}`, { SITE });
    expect(body, path).toMatch(/<!doctype html>/i);
    expect(response.headers.get("content-security-policy")).toContain("default-src 'none'");
  }
  const asset = await open(`${ORIGIN}/assets/app-1a2b.js`, { SITE });
  expect(asset.response.headers.get("content-type")).toContain("javascript");
});

test("without a site the dashboard answers at the homepage and documentation paths", async () => {
  for (const path of ["/", ...DOCS_PATHS]) {
    expect((await open(`${ORIGIN}${path}`, {})).body, path).toMatch(/<!doctype html>/i);
  }
});

test("the API answers with or without the site", async () => {
  for (const bindings of [{ SITE }, {}]) {
    expect((await open(`${ORIGIN}/api/health`, bindings)).body).toContain("ok");
  }
});

test("the workers.dev address sends people to the real one and leaves the api alone", async () => {
  const old = "https://opendesk.someone.workers.dev";
  const { response } = await open(`${old}/pair?x=1`, { SITE });
  expect(response.status).toBe(308);
  expect(response.headers.get("location")).toBe(`${ORIGIN}/pair?x=1`);
  expect((await open(`${old}/api/health`, { SITE })).response.status).toBe(200);
});

test("plain http moves to https before anything is served", async () => {
  for (const path of ["/", "/docs/guide.md", "/machines", "/api/config"]) {
    const { response } = await open(`http://opendesk.example${path}`, { SITE });
    expect(response.status, path).toBe(308);
    expect(response.headers.get("location")).toBe(`${ORIGIN}${path}`);
  }
});

test("the previous domain accepts its own installed hosts and keeps the same machine room", async () => {
  await migrateDatabase();
  const { machineId, hostKey } = await registerMachine();
  const previous = "https://old.example";
  const bindings = { ...env, PREVIOUS_ORIGIN: previous };
  const token = await signHostToken(hostKey, { aud: previous, mid: machineId });
  const headers = {
    upgrade: "websocket",
    "sec-websocket-protocol": signalingProtocols(token).join(", "),
  };
  const connect = (origin: string) =>
    worker.fetch(incoming(`${origin}/api/signal/${machineId}?role=host`, { headers }), bindings);
  expect((await connect(ORIGIN)).status).toBe(401);
  expect((await connect("https://old.example.other.example")).status).toBe(401);
  const response = await connect(previous);
  expect(response.status).toBe(101);
  response.webSocket?.accept();
  try {
    expect(await env.MACHINE_ROOMS.getByName(machineId).hostOnline()).toBe(true);
  } finally {
    response.webSocket?.close(1000);
  }
});
