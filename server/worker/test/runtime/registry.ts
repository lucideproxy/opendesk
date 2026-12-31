import { applyD1Migrations } from "cloudflare:test";
import { env, exports } from "cloudflare:workers";
import {
  generateSigningKey,
  randomChallenge,
  randomId,
  type SigningKey,
  signGrant,
  signHostToken,
} from "@opendesk/grants";
import { FORM_FACTOR_HEADER, type FormFactor, signalingProtocols } from "@opendesk/protocol";
import { schema } from "@opendesk/server";
import { drizzle } from "drizzle-orm/d1";

export const database = drizzle(env.DB, { schema });

const SIGN_IN_LIFETIME_MS = 86_400_000;

export type RegisteredMachine = { machineId: string; hostKey: SigningKey; deviceKey: SigningKey };

export async function migrateDatabase(): Promise<void> {
  await applyD1Migrations(env.DB, env.TEST_MIGRATIONS);
}

export async function registerMachine(): Promise<RegisteredMachine> {
  const [hostKey, deviceKey] = await Promise.all([generateSigningKey(), generateSigningKey()]);
  const machineId = randomId();
  const userId = randomId();
  const now = new Date();
  const createdAt = now.getTime();
  const account = { name: "Ada", email: `${userId}@example.com`, createdAt: now, updatedAt: now };
  await database.insert(schema.user).values({ id: userId, ...account });
  const sessionId = randomId();
  const expiresAt = new Date(createdAt + SIGN_IN_LIFETIME_MS);
  await database.insert(schema.session).values({
    id: sessionId,
    token: sessionId,
    userId,
    expiresAt,
    createdAt: now,
    updatedAt: now,
  });
  const device = { userId, key: deviceKey.publicKey, label: "Laptop", createdAt, sessionId };
  await database.insert(schema.devices).values(device);
  await database.insert(schema.machines).values({
    id: machineId,
    name: "Studio Mac",
    platform: "macos",
    hostKey: hostKey.publicKey,
    ownerId: userId,
    pairingId: randomId(),
    issuerKey: deviceKey.publicKey,
    issuerKind: "device",
    claimProof: randomChallenge(),
    createdAt,
  });
  return { machineId, hostKey, deviceKey };
}

export function incoming(url: string, init?: RequestInit) {
  return new Request(url, init) as Request<unknown, IncomingRequestCfProperties>;
}

export class RoomSocket {
  readonly #socket: WebSocket;
  readonly #received: string[] = [];
  #wake: () => void = () => {};

  constructor(socket: WebSocket) {
    this.#socket = socket;
    socket.addEventListener("message", (event) => {
      this.#received.push(String(event.data));
      this.#wake();
    });
    socket.accept();
  }

  async next(): Promise<string> {
    while (this.#received.length === 0) {
      await new Promise<void>((resolve) => {
        this.#wake = resolve;
      });
    }
    return this.#received.shift() ?? "";
  }

  send(message: unknown): void {
    this.#socket.send(typeof message === "string" ? message : JSON.stringify(message));
  }

  close(): void {
    this.#socket.close(1000);
  }
}

async function connect(
  machineId: string,
  role: string,
  token: string,
  extra: Record<string, string> = {},
): Promise<RoomSocket> {
  const url = `https://opendesk.example/api/signal/${machineId}?role=${role}`;
  const headers = {
    ...extra,
    upgrade: "websocket",
    "sec-websocket-protocol": signalingProtocols(token).join(", "),
  };
  const response = await exports.default.fetch(url, { headers });
  if (!response.webSocket) throw new Error(`the upgrade failed with ${response.status}`);
  return new RoomSocket(response.webSocket);
}

export async function connectHost(
  { machineId, hostKey }: RegisteredMachine,
  formFactor?: FormFactor,
) {
  const claims = { aud: "https://opendesk.example", mid: machineId };
  return connect(
    machineId,
    "host",
    await signHostToken(hostKey, claims),
    formFactor ? { [FORM_FACTOR_HEADER]: formFactor } : {},
  );
}

export async function connectViewer(
  { machineId, deviceKey }: RegisteredMachine,
  headers?: Record<string, string>,
) {
  const { publicKey: vk } = await generateSigningKey();
  const grant = await signGrant(deviceKey, { sub: "ada", aud: machineId, vk, perm: ["view"] });
  return { grant, socket: await connect(machineId, "viewer", grant, headers) };
}
