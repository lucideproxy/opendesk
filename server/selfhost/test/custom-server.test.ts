import { describe, expect, test } from "bun:test";
import { rm } from "node:fs/promises";
import { join } from "node:path";
import {
  type Mail,
  readSettings,
  type RunningServer,
  type ServerOptions,
  startServer,
} from "@opendesk/selfhost";
import { DASHBOARD_FIXTURE, temporaryFolder } from "./support/selfhost-server.ts";
import { PUBLIC_ORIGIN } from "./support/server-process.ts";

async function withServer(
  options: ServerOptions,
  check: (url: string, server: RunningServer) => Promise<void>,
) {
  const root = await temporaryFolder();
  const settings = readSettings({
    PUBLIC_ORIGIN,
    SERVER_NAME: "Desk test",
    AUTH_SECRET: "custom-server-test-secret-0123456789abcdef",
    HOST: "127.0.0.1",
    PORT: "0",
    OPENDESK_DATABASE: join(root, "desk.sqlite"),
    OPENDESK_DASHBOARD_DIR: options.dashboard ? join(root, "missing") : DASHBOARD_FIXTURE,
  });
  const server = await startServer(settings, options);
  try {
    await check(`http://127.0.0.1:${server.port}`, server);
  } finally {
    await server.stop();
    await rm(root, { recursive: true });
  }
}

describe("custom Bun server", () => {
  test("reserves the API and separates application routes from the dashboard", async () => {
    const requests: string[] = [];
    const options: ServerOptions = {
      dashboard(request) {
        requests.push(`page ${new URL(request.url).pathname}`);
        return new Response("Custom page");
      },
      async application(request) {
        requests.push(`app ${new URL(request.url).pathname}`);
        return new Response(await request.text());
      },
    };
    await withServer(options, async (url) => {
      const config = await fetch(`${url}/api/config`);
      expect(config.headers.get("cache-control")).toBe("no-store");
      expect(await config.json()).toMatchObject({ email: false, signup: true });
      for (const path of ["/api", "/api/app", "/api/auth/unknown"]) {
        expect((await fetch(url + path)).status).toBe(404);
      }
      expect((await fetch(`${url}/api/machines`)).status).toBe(401);
      expect((await fetch(`${url}/api/signal/unknown`)).ok).toBe(false);
      expect((await fetch(`${url}/`, { method: "POST" })).status).toBe(404);
      const post = { method: "POST", body: "message" };
      for (const origin of ["", "https://elsewhere.example"]) {
        const response = await fetch(`${url}/app/send`, { ...post, headers: { origin } });
        expect(response.status).toBe(403);
      }
      expect(requests).toEqual([]);

      const page = await fetch(`${url}/apple`);
      expect(await page.text()).toBe("Custom page");
      expect(page.headers.get("content-security-policy")).toContain("script-src 'self'");
      expect(page.headers.get("strict-transport-security")).toContain("max-age=");
      expect(await (await fetch(`${url}/`, { method: "HEAD" })).text()).toBe("");
      expect((await fetch(`${url}/app`)).status).toBe(200);
      const reply = await fetch(`${url}/app/send`, { ...post, headers: { origin: PUBLIC_ORIGIN } });
      expect(await reply.text()).toBe("message");
      expect(reply.headers.get("x-content-type-options")).toBe("nosniff");
      expect(requests).toEqual(["page /apple", "page /", "app /app", "app /app/send"]);
    });
  });

  test("sends verification mail and keeps the default dashboard and secure cookies", async () => {
    const messages: Mail[] = [];
    const mailer = {
      send(mail: Mail) {
        messages.push(mail);
      },
    };
    await withServer({ mailer }, async (url) => {
      expect(await (await fetch(`${url}/app`)).text()).toContain("<title>Desk test</title>");
      expect(await (await fetch(`${url}/api/config`)).json()).toMatchObject({ email: true });
      const post = (path: string, body: unknown) =>
        fetch(`${url}/api/auth/${path}`, {
          method: "POST",
          headers: { origin: PUBLIC_ORIGIN, "content-type": "application/json" },
          body: JSON.stringify(body),
        });
      const email = "test@example.com";
      const signup = await post("sign-up/email", {
        name: "Test",
        email,
        password: "correct horse battery staple",
      });
      expect(signup.status).toBe(200);
      expect(signup.headers.has("set-cookie")).toBe(false);
      expect(messages).toHaveLength(1);
      expect(messages[0]?.to).toBe(email);
      const link = messages[0]?.text
        .split("\n")
        .find((line) => line.startsWith(`${PUBLIC_ORIGIN}/verify-email#`));
      expect(link).toBeDefined();
      const verified = await post("verify-email", { token: link?.split("#")[1] });
      expect(verified.status).toBe(200);
      const [cookie] = verified.headers.getSetCookie();
      expect(cookie).toMatch(/^__Secure-/);
      expect(cookie).toMatch(/; HttpOnly/i);
      expect(cookie).toMatch(/; Secure/i);
      expect(cookie).toMatch(/; SameSite=Strict/i);
    });
  });

  test("drains a running application request when stopped more than once", async () => {
    const started = Promise.withResolvers<null>();
    const finish = Promise.withResolvers<Response>();
    await withServer(
      {
        application() {
          started.resolve(null);
          return finish.promise;
        },
      },
      async (url, server) => {
        const request = fetch(`${url}/app/pending`);
        await started.promise;
        const stopping = server.stop();
        finish.resolve(new Response("done"));
        expect(server.stop()).toBe(stopping);
        expect(await (await request).text()).toBe("done");
        await stopping;
      },
    );
  });
});
