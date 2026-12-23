import { toBase64Url } from "@dididesk/grants";
import { createApp } from "../../src/app.ts";
import { loadProjectKey } from "../../src/config.ts";
import { openMachineStore } from "../../src/machines/store.ts";
import { createSessions } from "../../src/sessions.ts";
import type { Machine } from "../../src/shared/api.ts";
import type { WebAssets } from "../../src/web-assets.ts";

export const APP_ORIGIN = "http://localhost:3000";

const PASSWORDS = { ada: "ada-demo-password", grace: "grace-demo-password" };
const EMPTY = { body: "", type: "text/plain" };
const NO_ASSETS: WebAssets = { "/": EMPTY, "/app.js": EMPTY, "/styles.css": EMPTY };

type Send = (request: Request) => Response | Promise<Response>;

export class Visitor {
  #cookie = "";

  constructor(private readonly send: Send) {}

  async request(
    method: string,
    path: string,
    body?: object,
    origin: string | null = APP_ORIGIN,
  ): Promise<Response> {
    const headers = new Headers({ cookie: this.#cookie });
    if (origin !== null) headers.set("origin", origin);
    if (body) headers.set("content-type", "application/json");
    const request = new Request(new URL(path, APP_ORIGIN), {
      method,
      headers,
      ...(body && { body: JSON.stringify(body) }),
    });
    const response = await this.send(request);
    const [cookie] = response.headers.getSetCookie();
    if (cookie !== undefined) this.#cookie = cookie.split(";")[0] ?? "";
    return response;
  }
}

export function machine(name: string): Machine {
  return {
    machineId: `machine-${name}-0123456789`,
    hostKey: "A".repeat(43),
    name,
    platform: "macos",
  };
}

export async function createSite(
  didiDeskOrigin = "http://opendesk.invalid",
  assets: WebAssets = NO_ASSETS,
) {
  const projectKey = await loadProjectKey(toBase64Url(crypto.getRandomValues(new Uint8Array(32))));
  const machines = openMachineStore(":memory:");
  const config = {
    didiDeskOrigin,
    appOrigin: APP_ORIGIN,
    projectKey,
    port: 0,
    databasePath: ":memory:",
  };
  const app = createApp({ config, machines, sessions: createSessions(), assets });
  const visitor = () => new Visitor((request) => app.fetch(request));

  return {
    config,
    projectKey,
    machines,
    visitor,
    async signedIn(name: keyof typeof PASSWORDS): Promise<Visitor> {
      const signedIn = visitor();
      const response = await signedIn.request("POST", "/api/login", {
        name,
        password: PASSWORDS[name],
      });
      if (response.status !== 204) throw new Error(`sign in answered ${response.status}`);
      return signedIn;
    },
  };
}

export const VIEWER_KEY = "A".repeat(43);
export const grantRequest = { viewerKey: VIEWER_KEY, access: "control" };
