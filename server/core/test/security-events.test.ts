import { afterEach, describe, expect, test } from "bun:test";
import type { SecurityEventEntry } from "../src/support/log.ts";
import {
  createEventBudget,
  createSecurityEvents,
  identifyUser,
  MAX_EVENTS_PER_KIND,
  MAX_EVENTS_PER_SOURCE,
  type SecurityEventMode,
} from "../src/support/security-events.ts";
import { contractEnvironment, type ContractServer } from "./contract/index.ts";
import { ApiClient } from "./contract/support/client.ts";
import { sessionOffer, sessionRequest } from "./contract/support/messages.ts";
import {
  addDevice,
  addProject,
  grantFor,
  pairHost,
  PASSWORD,
  projectClient,
  randomEmail,
} from "./contract/support/people.ts";
import { openHost, openViewer } from "./contract/support/rooms.ts";
import { openSocket } from "./contract/support/socket.ts";
import { startBunServerWith } from "./support/bun-server.ts";
import { createTestClock } from "./support/clock.ts";
import { createFakeRoom, createRelayProvider } from "./support/fake-room.ts";

const SIGN_IN = "/api/auth/sign-in/email";
const SIGN_UP = "/api/auth/sign-up/email";
const IDENTITY = { userHash: "user-hash", accountHash: "account-hash" };
const FIELDS = new Set([
  "level",
  "message",
  "at",
  "event",
  "outcome",
  "route",
  "userHash",
  "accountHash",
  "ip",
]);

let server: ContractServer | undefined;
afterEach(async () => {
  await server?.stop();
  server = undefined;
});

function createRecorder(mode: SecurityEventMode) {
  const entries: SecurityEventEntry[] = [];
  const clock = createTestClock(Date.parse("2027-01-01T00:00:00Z"));
  const services = {
    configuration: { securityEvents: mode },
    clock,
    log: (entry: unknown) => entries.push(entry as SecurityEventEntry),
  };
  return { entries, clock, events: createSecurityEvents(services, createEventBudget()) };
}

function recordingRoom(changes: Parameters<typeof createFakeRoom>[0] = {}) {
  const recorder = createRecorder("ip");
  const { provider } = createRelayProvider();
  const room = createFakeRoom({
    events: recorder.events,
    iceProviders: { direct: provider },
    ...changes,
  });
  return { ...recorder, room };
}

test.each(["hashed", "ip", "off"])(
  "discloses the %s logging mode on the public config",
  async (mode) => {
    const running = await start(mode);
    const response = await new ApiClient(running.server).get("/api/config");
    expect((response.body as { securityEvents?: string }).securityEvents).toBe(
      mode === "off" ? undefined : mode,
    );
  },
);

async function start(mode: string, mailed = false) {
  const lines: string[] = [];
  const mailer = mailed ? { send: () => {} } : null;
  const running = await startBunServerWith(
    { ...contractEnvironment, SECURITY_EVENTS: mode },
    { mailer, log: (entry) => lines.push(JSON.stringify(entry)) },
  );
  server = running;
  const taken = () => lines.map((line) => JSON.parse(line) as SecurityEventEntry);
  return { server: running, lines, taken };
}

function summaries(entries: SecurityEventEntry[]): string[] {
  return entries.map(({ event, outcome }) => (outcome ? `${event} ${outcome}` : event));
}

function userIdOf(body: unknown): string {
  return (body as { user: { id: string } }).user.id;
}

describe("recorded entries", () => {
  const admitted = { event: "viewer.admitted", ...IDENTITY, source: "a" } as const;

  test("are only written when turned on", () => {
    const { entries, events } = createRecorder("off");
    events.record({ ...admitted, address: "192.0.2.1" });
    expect(entries).toEqual([]);
    expect(events.loggableAddress("192.0.2.1")).toBeUndefined();
  });

  test("keep an address only in ip mode and only if it is one", () => {
    const hashed = createRecorder("hashed");
    hashed.events.record({ ...admitted, address: "192.0.2.1" });
    expect(JSON.stringify(hashed.entries)).not.toContain("192.0.2.1");

    const { events } = createRecorder("ip");
    expect(events.loggableAddress("192.0.2.1")).toBe("192.0.2.1");
    expect(events.loggableAddress("::ffff:192.0.2.1")).toBe("192.0.2.1");
    expect(events.loggableAddress("2001:DB8::1")).toBe("2001:db8::1");
    for (const text of [
      "",
      "unknown",
      "192.0.2.1, 192.0.2.2",
      "192.0.2.1:443",
      "192.0.2.999",
      "192.0.2.1\n",
      " 192.0.2.1",
      "192.0.2.0/24",
      "fe80::1%eth0",
      "fe80::%secret",
      "ada@example.com",
      "1".repeat(5000),
    ]) {
      expect(events.loggableAddress(text), JSON.stringify(text)).toBeUndefined();
    }
  });

  test("never carry a field that is not on the list", () => {
    const { entries, events } = createRecorder("ip");
    const extra = { email: "ada@example.com", token: "secret" };
    events.record({ ...admitted, ...extra });
    expect(Object.keys(entries[0] ?? {}).filter((field) => !FIELDS.has(field))).toEqual([]);
    expect(entries[0]?.at).toBe("2027-01-01T00:00:00.000Z");
  });

  test("stop at a limit per source and start again a minute later", () => {
    const { entries, clock, events } = createRecorder("hashed");
    const attempt = () => {
      for (let count = 0; count < MAX_EVENTS_PER_SOURCE + 20; count += 1) events.record(admitted);
    };
    attempt();
    expect(entries).toHaveLength(MAX_EVENTS_PER_SOURCE + 1);
    expect(entries.at(-1)).toMatchObject({
      event: "events.suppressed",
      suppressed: "viewer.admitted",
    });
    events.record({ ...admitted, source: "b" });
    expect(entries).toHaveLength(MAX_EVENTS_PER_SOURCE + 2);
    clock.advance(60_000);
    events.record(admitted);
    expect(entries.at(-1)?.event).toBe("viewer.admitted");
  });

  test("stop at a limit per kind, which leaves room for the other kinds", () => {
    const { entries, events } = createRecorder("hashed");
    const limited = { event: "auth.sign-in", outcome: "rate-limited" } as const;
    for (let source = 0; source < MAX_EVENTS_PER_KIND + 50; source += 1) {
      events.record({ ...limited, source: String(source) });
      events.record({ ...limited, source: String(source) });
    }
    expect(entries.filter(({ outcome }) => outcome === "rate-limited")).toHaveLength(
      MAX_EVENTS_PER_KIND,
    );
    expect(entries.filter(({ event }) => event === "events.suppressed")).toHaveLength(1);
    events.record(admitted);
    expect(entries.at(-1)?.event).toBe("viewer.admitted");
  });
});

describe("the server", () => {
  test("records nothing by default", async () => {
    const running = await start("");
    const client = new ApiClient(running.server);
    await client.post(SIGN_UP, { name: "Ada", email: randomEmail(), password: PASSWORD });
    const issuer = await addDevice(client);
    const machine = await pairHost(running.server, issuer);
    await openHost(running.server, machine);
    await openViewer(running.server, machine, issuer);
    expect(running.lines).toEqual([]);
  });

  test("ties sign-up, sign-in, viewing and routes to one pseudonymous user", async () => {
    const running = await start("hashed");
    const address = "198.51.100.7";
    const client = new ApiClient(running.server, running.server.clientHeaders(address));
    const account = { name: "Ada Private", email: randomEmail(), password: PASSWORD };
    const created = await client.post(SIGN_UP, account);
    const userId = userIdOf(created.body);
    const issuer = await addDevice(client);
    const machine = await pairHost(running.server, issuer);
    const { socket: host } = await openHost(running.server, machine);
    const { socket: viewer, grant } = await openViewer(running.server, machine, issuer);
    const request = sessionRequest(grant, "direct");
    viewer.send(request);
    await viewer.next("session.ice");
    await host.next("session.request");
    await client.post(SIGN_IN, account);

    const entries = running.taken();
    expect(summaries(entries)).toEqual([
      "auth.sign-up succeeded",
      "viewer.admitted",
      "session.route-issued",
      "auth.sign-in succeeded",
    ]);
    const identity = await identifyUser(userId);
    for (const entry of entries) expect(entry).toMatchObject(identity);
    expect(entries[2]?.route).toBe("direct");

    const { machineId, key } = machine;
    const secrets = [userId, machineId, key.publicKey, issuer.key.publicKey, grant];
    const written = running.lines.join("\n");
    for (const secret of [...Object.values(account), ...secrets, request.sessionId, address]) {
      expect(written).not.toContain(secret);
    }
  });

  test("adds the client address in ip mode and never for a host", async () => {
    const running = await start("ip");
    const headers = running.server.clientHeaders("198.51.100.7");
    const client = new ApiClient(running.server, { ...headers, "x-forwarded-for": "203.0.113.9" });
    await client.post(SIGN_UP, { name: "Ada", email: randomEmail(), password: PASSWORD });
    const forged = new ApiClient(running.server, running.server.clientHeaders("not an address"));
    await forged.post(SIGN_IN, { email: randomEmail(), password: PASSWORD });
    const [signedUp, refused] = running.taken();
    expect(signedUp?.ip).toBe("198.51.100.7");
    expect(refused).toMatchObject({ event: "auth.sign-in", outcome: "refused" });
    expect(refused).not.toHaveProperty("ip");
    expect(running.lines.join("\n")).not.toContain("203.0.113.9");
  });

  test("tells project users apart and keeps their names out", async () => {
    const running = await start("hashed");
    const owner = new ApiClient(running.server);
    const account = { name: "Ada", email: randomEmail(), password: PASSWORD };
    const ownerId = userIdOf((await owner.post(SIGN_UP, account)).body);
    const project = await addProject(owner);
    for (const subject of ["customer-1", "customer-2"]) {
      const issuer = await projectClient(running.server, project, subject);
      const { machineId } = await pairHost(running.server, issuer);
      const grant = await grantFor(project, machineId, { subject });
      await openSocket(running.server, machineId, "viewer", grant);
    }
    const viewers = running.taken().filter(({ event }) => event === "viewer.admitted");
    const { accountHash } = await identifyUser(ownerId);
    expect(viewers.map((viewer) => viewer.accountHash)).toEqual([accountHash, accountHash]);
    expect(new Set(viewers.map(({ userHash }) => userHash)).size).toBe(2);
    expect(running.lines.join("\n")).not.toContain("customer-");
  });

  test("records failed sign-ins and one line for a rate-limited address", async () => {
    const running = await start("hashed");
    const client = new ApiClient(running.server);
    const attempt = { email: randomEmail(), password: PASSWORD };
    const statuses: number[] = [];
    for (let count = 0; count < 14; count += 1) {
      statuses.push((await client.post(SIGN_IN, attempt)).status);
    }
    const seen = summaries(running.taken());
    const refused = statuses.filter((status) => status === 401).length;
    expect(seen.filter((entry) => entry === "auth.sign-in refused")).toHaveLength(refused);
    const limited = seen.filter((entry) => entry === "auth.sign-in rate-limited").length;
    expect(limited).toBeGreaterThanOrEqual(1);
    expect(limited).toBeLessThanOrEqual(2);
    expect(running.taken().some(({ userHash }) => userHash !== undefined)).toBe(false);
    expect(running.lines.join("\n")).not.toContain(attempt.email);
  });

  test("records a malformed body without repeating it", async () => {
    const running = await start("hashed");
    const client = new ApiClient(running.server);
    const reply = await client.send("POST", SIGN_IN, "private-text", {
      "content-type": "text/plain",
    });
    expect(reply.status).toBe(400);
    expect(summaries(running.taken())).toEqual(["auth.sign-in refused"]);
    expect(running.lines.join("\n")).not.toContain("private-text");
  });

  test("does not count a repeated sign-up as an account, and answers it the same", async () => {
    const running = await start("hashed", true);
    const client = new ApiClient(running.server);
    const account = { name: "Ada", email: randomEmail(), password: PASSWORD };
    const first = await client.post(SIGN_UP, account);
    const repeated = await client.post(SIGN_UP, account);
    expect(repeated.status).toBe(first.status);
    expect(Object.keys(repeated.body as object)).toEqual(Object.keys(first.body as object));
    expect((await client.post(SIGN_IN, account)).status).toBe(403);
    const entries = running.taken();
    expect(summaries(entries)).toEqual([
      "auth.sign-up succeeded",
      "auth.sign-up refused",
      "auth.sign-in unconfirmed",
    ]);
    expect(entries[1]).not.toHaveProperty("userHash");
  });
});

describe("a room", () => {
  test("forgets the address once the viewer is admitted", async () => {
    const { entries, room } = recordingRoom();
    const viewer = await room.connectViewer(undefined, "192.0.2.1");
    expect(entries).toMatchObject([{ event: "viewer.admitted", ...IDENTITY, ip: "192.0.2.1" }]);
    expect(viewer.peer).not.toHaveProperty("address");
    expect(viewer.received.join("\n")).not.toContain("192.0.2.1");
  });

  test("does not record a viewer that it turns away", async () => {
    const { entries, room } = recordingRoom({ machineIssuers: () => Promise.resolve([]) });
    const viewer = await room.connectViewer();
    expect(viewer.closeCode).not.toBeNull();
    expect(entries).toEqual([]);
  });

  test("records issued routes but not refusals, pings or signaling", async () => {
    const { entries, room } = recordingRoom();
    const viewer = await room.connectViewer();
    await room.deliver(viewer, sessionRequest("grant.a.b", "direct"));
    expect(summaries(entries)).toEqual(["viewer.admitted"]);
    const host = await room.connectHost();
    const request = sessionRequest("grant.a.b", "direct");
    await room.deliver(viewer, request);
    await room.deliver(host, sessionOffer(request.sessionId));
    await room.deliver(viewer, "ping");
    await room.deliver(viewer, sessionRequest("grant.a.b", "coturn"));
    expect(summaries(entries)).toEqual(["viewer.admitted", "session.route-issued"]);
    expect(entries[1]).toMatchObject({ route: "direct", ...IDENTITY });
    expect(entries[1]?.ip).toBeUndefined();
  });
});
