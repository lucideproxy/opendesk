import { randomId } from "@opendesk/grants";
import type { FormFactor } from "@opendesk/protocol";
import type { RateLimiter } from "../../src/limits/limiter.ts";
import type { HostPeer, Peer, RoomConnection, ViewerPeer } from "../../src/signaling/peers.ts";
import { type RoomServices, SignalingRoom } from "../../src/signaling/room.ts";
import { createRelayLeaseStore } from "../../src/store/relay-leases.ts";
import type { LogEntry } from "../../src/support/log.ts";
import { createEventBudget, createSecurityEvents } from "../../src/support/security-events.ts";
import { createTestClock } from "./clock.ts";
import { createTestDatabase } from "./database.ts";

export const MACHINE_ID = "machine_0123456789AB";
export const ISSUER = "issuer";
export const OTHER_ISSUER = "other issuer";
export const BROWSER = {
  key: "A".repeat(43),
  label: "Chrome on Mac",
  signedInAt: 1_900_000_000_000,
};
export const unlimited: RateLimiter = { consume: () => Promise.resolve(true) };

type Message = { type: string } & Record<string, unknown>;

export class FakeSocket {
  readonly received: string[] = [];
  readonly #journal: string[];
  closeCode: number | null = null;
  pongAt: number | null = null;
  #attachment: string;

  constructor(peer: Peer, journal: string[]) {
    this.#journal = journal;
    this.#attachment = JSON.stringify(peer);
  }

  get peer(): Peer {
    return JSON.parse(this.#attachment) as Peer;
  }

  connection(): RoomConnection {
    return {
      peer: this.peer,
      savePeer: (peer) => {
        this.#attachment = JSON.stringify(peer);
      },
      send: (text) => {
        this.received.push(text);
        this.#journal.push(`${this.peer.role} ${/"type":"([^"]+)"/.exec(text)?.[1] ?? text}`);
      },
      close: (code) => {
        this.closeCode = code;
        this.#journal.push(`${this.peer.role} ${code}`);
      },
      automaticPongAt: () => this.pongAt,
    };
  }

  take(): Message[] {
    return this.received.splice(0).map((text) => JSON.parse(text) as Message);
  }
}

export function createRelayProvider() {
  const revoked: string[] = [];
  let issued = 0;
  const provider = {
    lifetimeSeconds: 86_400,
    issue: () => {
      issued += 1;
      const username = `user-${issued}`;
      const server = { urls: ["turn:turn.example"], username, credential: "secret" };
      return Promise.resolve({ iceServers: [server], revocation: username });
    },
    revoke: (username: string) => {
      revoked.push(username);
      return Promise.resolve();
    },
  };
  return { provider, revoked };
}

function viewerPeer(pingedAt: number, issuer = ISSUER, address?: string): ViewerPeer {
  const base = { role: "viewer" as const, id: randomId(), machineId: MACHINE_ID, ready: false };
  const peer: ViewerPeer = {
    ...base,
    pingedAt,
    issuer,
    userHash: "user-hash",
    accountHash: "account-hash",
    sessions: [],
    ...(address !== undefined && { address }),
  };
  return peer;
}

export function createFakeRoom(
  changes: Partial<RoomServices> = {},
  database = createTestDatabase(),
) {
  const clock = createTestClock();
  const logs: LogEntry[] = [];
  const seen: { at: number; formFactor: FormFactor | undefined }[] = [];
  const journal: string[] = [];
  const wakes: number[] = [];
  const sockets = new Set<FakeSocket>();
  const configuration = { securityEvents: "off" } as const;
  const log = (entry: LogEntry) => logs.push(entry);
  const services: RoomServices = {
    routes: ["cloudflare", "coturn", "direct"],
    routeTimeoutMs: 4000,
    iceProviders: {},
    relayUsage: null,
    relayLeases: createRelayLeaseStore(database),
    limiter: unlimited,
    clock,
    log,
    events: createSecurityEvents({ configuration, clock, log }, createEventBudget()),
    confirmGrant: () => Promise.resolve({ browser: BROWSER }),
    machineIssuers: () => Promise.resolve([ISSUER, OTHER_ISSUER]),
    machineSeen: (_machineId, at, formFactor) => {
      seen.push({ at, formFactor });
      return Promise.resolve();
    },
    ...changes,
  };
  const freshRoom = () =>
    new SignalingRoom(
      services,
      () =>
        [...sockets]
          .filter((socket) => socket.closeCode === null)
          .map((socket) => socket.connection()),
      (_machineId, at) => {
        wakes.push(at);
        return Promise.resolve();
      },
    );

  function accept(peer: Peer) {
    const socket = new FakeSocket(peer, journal);
    sockets.add(socket);
    return { socket, joined: freshRoom().join(socket.connection()) };
  }

  async function connect(peer: Peer): Promise<FakeSocket> {
    const { socket, joined } = accept(peer);
    await joined;
    return socket;
  }

  function hostPeer(formFactor?: FormFactor): HostPeer {
    const pingedAt = clock.now().getTime();
    const base = { role: "host" as const, id: randomId(), machineId: MACHINE_ID, ready: false };
    const peer: HostPeer = {
      ...base,
      pingedAt,
      revokedBeforeReady: [],
      disconnectBeforeReady: false,
      ...(formFactor && { formFactor }),
    };
    return peer;
  }

  return {
    clock,
    logs,
    seen,
    journal,
    wakes,
    crash: () => sockets.clear(),
    freshRoom,
    joinHost: () => accept(hostPeer()),
    joinViewer: () => accept(viewerPeer(clock.now().getTime())),
    connectHost: (formFactor?: FormFactor) => connect(hostPeer(formFactor)),
    connectViewer: (issuer?: string, address?: string) =>
      connect(viewerPeer(clock.now().getTime(), issuer, address)),
    deliver: (socket: FakeSocket, message: unknown) =>
      freshRoom().receive(
        socket.connection(),
        typeof message === "string" ? message : JSON.stringify(message),
      ),
    leave: async (socket: FakeSocket) => {
      const { peer } = socket;
      sockets.delete(socket);
      await freshRoom().leave(peer);
    },
  };
}
