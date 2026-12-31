import {
  type FormFactor,
  FromHost,
  FromViewer,
  MAX_MESSAGE_BYTES,
  parseMessage,
  type ServerReady as ServerReadySchema,
} from "@opendesk/protocol";
import type * as v from "valibot";
import { describeError } from "../support/log.ts";
import { CLOSE } from "./close-codes.ts";
import { type Member, RoomMembers } from "./members.ts";
import { MessageBudget } from "./message-budget.ts";
import { send, sendError } from "./outbox.ts";
import type { HostPeer, Peer, RoomConnection } from "./peers.ts";
import type { WakeAt } from "./relay-leases.ts";
import { RoomSessions, type SessionServices } from "./sessions.ts";

const MAX_VIEWERS_PER_ISSUER = 16;
const MAX_VIEWERS_PER_MACHINE = 32;

const encoder = new TextEncoder();

export type RoomServices = SessionServices & {
  routeTimeoutMs: number;
  machineIssuers: (machineId: string) => Promise<string[] | null>;
  machineSeen: (machineId: string, at: number, formFactor?: FormFactor) => Promise<void>;
};
type ServerReady = v.InferOutput<typeof ServerReadySchema>;

export class SignalingRoom {
  readonly #services: RoomServices;
  readonly #members: RoomMembers;
  readonly #sessions: RoomSessions;
  readonly #budget: MessageBudget;

  constructor(services: RoomServices, connections: () => Iterable<RoomConnection>, wakeAt: WakeAt) {
    this.#services = services;
    this.#members = new RoomMembers(connections, services.clock);
    this.#sessions = new RoomSessions(services, this.#members, wakeAt);
    this.#budget = new MessageBudget(services.clock);
  }

  async join(connection: RoomConnection): Promise<void> {
    const { id, machineId } = connection.peer;
    if (connection.peer.role === "host") {
      this.#replaceHosts(id);
    } else if (this.#isCrowded(connection.peer.issuer)) {
      connection.close(CLOSE.crowded.code, CLOSE.crowded.reason);
      return;
    }
    let issuers: string[] | null;
    try {
      issuers = await this.#services.machineIssuers(machineId);
    } catch (error) {
      const message = "reading the machine's issuers failed";
      this.#services.log({ level: "error", message, machineId, error: describeError(error) });
      connection.close(CLOSE.failed.code, CLOSE.failed.reason);
      return;
    }
    const joined = this.#members.find(id);
    if (!joined) return;
    const { peer } = joined;
    if (!issuers || (peer.role === "viewer" && !issuers.includes(peer.issuer))) {
      joined.close(CLOSE.removed.code, CLOSE.removed.reason);
    } else if (peer.role === "host") {
      await this.#admitHost({ connection: joined, peer }, issuers);
    } else {
      const { address, ...admitted } = peer;
      const { userHash, accountHash } = peer;
      joined.savePeer({ ...admitted, ready: true });
      this.#sendReady(joined, { hostOnline: this.hostOnline() });
      const event = "viewer.admitted";
      this.#services.events.record({ event, address, userHash, accountHash, source: userHash });
    }
  }

  async receive(
    connection: RoomConnection,
    data: string | ArrayBuffer | Uint8Array,
  ): Promise<void> {
    const { peer } = connection;
    if (!this.#members.find(peer.id)?.peer.ready) return;
    if (typeof data !== "string") {
      connection.close(CLOSE.unsupportedData.code, CLOSE.unsupportedData.reason);
      return;
    }
    const bytes = encoder.encode(data).length;
    if (bytes > MAX_MESSAGE_BYTES) {
      connection.close(CLOSE.messageTooLarge.code, CLOSE.messageTooLarge.reason);
    } else if (!this.#budget.spend(peer.id, bytes)) {
      connection.close(CLOSE.flooding.code, CLOSE.flooding.reason);
    } else if (data === "ping") {
      this.#pong(connection);
    } else {
      await this.#handle(connection, data);
    }
  }

  async leave(peer: Peer): Promise<void> {
    this.#budget.forget(peer.id);
    if (peer.role === "viewer") {
      await this.#sessions.releaseAll(peer);
    } else if (!this.#members.hosts().some((host) => host.peer.id !== peer.id)) {
      this.#announceHost(false);
      await this.#recordSeen(peer.machineId);
    }
  }

  async wake(machineId: string): Promise<void> {
    await this.#sessions.renewLeases(machineId);
  }

  hostOnline(): boolean {
    return this.#members.liveHost() !== undefined;
  }

  async disconnectAll(): Promise<void> {
    await this.#disconnect(() => true);
  }

  async disconnectIssuer(issuer: string): Promise<void> {
    for (const { connection, peer } of this.#members.hosts()) {
      if (peer.ready) {
        send(connection, { type: "server.revoked", issuer });
      } else {
        const revokedBeforeReady = [...peer.revokedBeforeReady, issuer];
        connection.savePeer({ ...peer, revokedBeforeReady });
      }
    }
    await this.#disconnect((peer) => peer.role === "viewer" && peer.issuer === issuer);
  }

  async endSessions(): Promise<void> {
    for (const { connection, peer } of this.#members.hosts()) {
      if (peer.ready) send(connection, { type: "server.disconnect" });
      else connection.savePeer({ ...peer, disconnectBeforeReady: true });
    }
    await this.#disconnect((peer) => peer.role === "viewer");
  }

  async #admitHost(
    { connection, peer }: Member<HostPeer>,
    admitted: readonly string[],
  ): Promise<void> {
    connection.savePeer({
      ...peer,
      ready: true,
      revokedBeforeReady: [],
      disconnectBeforeReady: false,
    });
    const issuers = admitted.filter((issuer) => !peer.revokedBeforeReady.includes(issuer));
    this.#sendReady(connection, { hostOnline: true, issuers });
    if (peer.disconnectBeforeReady) send(connection, { type: "server.disconnect" });
    this.#announceHost(true);
    await this.#recordSeen(peer.machineId, peer.formFactor);
  }

  #sendReady(connection: RoomConnection, state: Pick<ServerReady, "hostOnline" | "issuers">): void {
    const { role, machineId } = connection.peer;
    const { routes, routeTimeoutMs } = this.#services;
    send(connection, {
      type: "server.ready",
      role,
      machineId,
      routes: [...routes],
      routeTimeoutMs,
      ...state,
    });
  }

  async #disconnect(matches: (peer: Peer) => boolean): Promise<void> {
    const removed = this.#members.all().filter(({ peer }) => matches(peer));
    await Promise.all(
      removed.map(async (connection) => {
        const { peer } = connection;
        if (peer.role === "viewer") connection.savePeer({ ...peer, sessions: [] });
        connection.close(CLOSE.removed.code, CLOSE.removed.reason);
        if (peer.role === "viewer") await this.#sessions.releaseAll(peer);
      }),
    );
  }

  async #handle(connection: RoomConnection, text: string): Promise<void> {
    const { peer } = connection;
    if (peer.role === "host") {
      const message = parseMessage(FromHost, text);
      if (message) await this.#sessions.handleHost(message);
      else sendError(connection, "bad-message");
    } else {
      const message = parseMessage(FromViewer, text);
      if (message) await this.#sessions.handleViewer({ connection, peer }, message);
      else sendError(connection, "bad-message");
    }
  }

  #isCrowded(issuer: string): boolean {
    const viewers = this.#members.viewers();
    const ofIssuer = viewers.filter(({ peer }) => peer.issuer === issuer);
    return viewers.length > MAX_VIEWERS_PER_MACHINE || ofIssuer.length > MAX_VIEWERS_PER_ISSUER;
  }

  #replaceHosts(newestId: string): void {
    for (const { connection, peer } of this.#members.hosts()) {
      if (peer.id !== newestId) connection.close(CLOSE.replaced.code, CLOSE.replaced.reason);
    }
  }

  #pong(connection: RoomConnection): void {
    const pingedAt = this.#services.clock.now().getTime();
    connection.savePeer({ ...connection.peer, pingedAt });
    connection.send("pong");
  }

  #announceHost(hostOnline: boolean): void {
    for (const { connection, peer } of this.#members.viewers()) {
      if (peer.ready) send(connection, { type: "server.presence", hostOnline });
    }
  }

  async #recordSeen(machineId: string, formFactor?: FormFactor): Promise<void> {
    const { clock, log, machineSeen } = this.#services;
    try {
      await machineSeen(machineId, clock.now().getTime(), formFactor);
    } catch (error) {
      const message = "recording machine activity failed";
      log({ level: "error", message, machineId, error: describeError(error) });
    }
  }
}
