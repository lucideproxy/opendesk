import { writeFile } from "node:fs/promises";
import {
  type Browser,
  type BrowserContext,
  type BrowserContextOptions,
  type Page,
  test as base,
} from "@playwright/test";
import { type Account, registerDevice, signIn, signUp } from "../lib/account.ts";
import { type FakeCloudflare, startFakeCloudflare } from "../lib/fake-cloudflare.ts";
import { type Host, type HostOptions, startHost } from "../lib/host.ts";
import { type RunningServer, type ServerOptions, startServer } from "../lib/server.ts";
import { removeDirectory, temporaryDirectory } from "../lib/temp.ts";
import { startTurnRelay, type TurnRelay } from "../lib/turn.ts";
import { instrument, openViewerPage, viewerLog } from "../lib/viewer.ts";

export type ViewerHandle = {
  context: BrowserContext;
  page: Page;
  account: Account;
  deviceKey: string;
};

export class Lab {
  private readonly cleanups: (() => Promise<unknown>)[] = [];
  readonly logs: { name: string; read: () => string | Promise<string> }[] = [];

  constructor(private readonly browser: Browser) {}

  async relay(name: string): Promise<TurnRelay> {
    const relay = await startTurnRelay(name);
    return this.keep(name, relay);
  }

  async cloudflare(relay: TurnRelay): Promise<FakeCloudflare> {
    const api = await startFakeCloudflare(relay);
    this.cleanups.push(() => api.stop());
    return api;
  }

  async server(options: Omit<ServerOptions, "directory">): Promise<RunningServer> {
    const directory = await this.directory("server");
    return this.keep("server", await startServer({ ...options, directory }));
  }

  async host(server: RunningServer, options?: HostOptions): Promise<Host> {
    const host = await startHost(server.origin, options);
    this.cleanups.push(() => host.dispose());
    this.logs.push({ name: "host", read: () => host.logs() });
    return host;
  }

  async viewer(server: RunningServer, account?: Account): Promise<ViewerHandle> {
    const context = await this.browser.newContext();
    this.cleanups.push(() => context.close());
    await instrument(context, server.origin);
    const page = await context.newPage();
    const messages: string[] = [];
    page.on("console", (message) => messages.push(message.text()));
    const signedIn = account ?? (await signUp(page, server.origin));
    if (account) await signIn(page, server.origin, account);
    await openViewerPage(page, server.origin);
    this.logs.push({
      name: "viewer",
      read: async () => [JSON.stringify(await viewerLog(page), null, 2), ...messages].join("\n"),
    });
    const deviceKey = await openDevice(page, signedIn.userId);
    await registerDevice(page, server.origin, await proveKey(page));
    return { context, page, account: signedIn, deviceKey };
  }

  async browserPage(server: RunningServer, options?: BrowserContextOptions): Promise<Page> {
    const context = await this.browser.newContext(options);
    this.cleanups.push(() => context.close());
    await instrument(context, server.origin);
    return context.newPage();
  }

  async anotherTab(viewer: ViewerHandle, server: RunningServer): Promise<ViewerHandle> {
    const page = await viewer.context.newPage();
    await openViewerPage(page, server.origin);
    await openDevice(page, viewer.account.userId);
    return { ...viewer, page };
  }

  async dispose(): Promise<void> {
    const failures: unknown[] = [];
    for (const cleanup of this.cleanups.toReversed()) {
      try {
        await cleanup();
      } catch (error) {
        failures.push(error);
      }
    }
    if (failures.length > 0)
      throw new AggregateError(failures, "the lab did not shut down cleanly");
  }

  private async directory(label: string): Promise<string> {
    const directory = await temporaryDirectory(label);
    this.cleanups.push(() => removeDirectory(directory));
    return directory;
  }

  private keep<Service extends { stop(): Promise<void>; logs(): string }>(
    name: string,
    service: Service,
  ): Service {
    this.cleanups.push(() => service.stop());
    this.logs.push({ name, read: () => service.logs() });
    return service;
  }
}

function openDevice(page: Page, userId: string): Promise<string> {
  return page.evaluate((id) => window.opendeskViewer.open(id), userId);
}

export function proveKey(page: Page): Promise<string> {
  return page.evaluate(() => window.opendeskViewer.prove());
}

export const test = base.extend<{ lab: Lab }>({
  lab: async ({ browser }, use, testInfo) => {
    const lab = new Lab(browser);
    try {
      await use(lab);
    } finally {
      if (testInfo.status !== testInfo.expectedStatus) {
        for (const [index, { name, read }] of lab.logs.entries()) {
          const path = testInfo.outputPath(`${index}-${name}.log`);
          await writeFile(path, await read());
          await testInfo.attach(`${name}.log`, { path, contentType: "text/plain" });
        }
      }
      await lab.dispose();
    }
  },
});
