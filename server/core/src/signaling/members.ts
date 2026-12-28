import type { Clock } from "../support/clock.ts";
import { CLOSE } from "./close-codes.ts";
import type { HostPeer, Peer, RoomConnection, ViewerPeer } from "./peers.ts";
import { findSession } from "./viewer-sessions.ts";

const SILENCE_LIMIT_MS = 90_000;

export type Member<P extends Peer> = { connection: RoomConnection; peer: P };

export class RoomMembers {
  readonly #connections: () => Iterable<RoomConnection>;
  readonly #clock: Clock;

  constructor(connections: () => Iterable<RoomConnection>, clock: Clock) {
    this.#connections = connections;
    this.#clock = clock;
  }

  all(): RoomConnection[] {
    return [...this.#connections()];
  }

  find(peerId: string): RoomConnection | undefined {
    return this.all().find(({ peer }) => peer.id === peerId);
  }

  hosts(): Member<HostPeer>[] {
    return this.all().flatMap((connection) => {
      const { peer } = connection;
      return peer.role === "host" ? [{ connection, peer }] : [];
    });
  }

  viewers(): Member<ViewerPeer>[] {
    return this.all().flatMap((connection) => {
      const { peer } = connection;
      return peer.role === "viewer" ? [{ connection, peer }] : [];
    });
  }

  liveHost(): Member<HostPeer> | undefined {
    const ready = this.hosts().filter(({ peer }) => peer.ready);
    return ready.filter((host) => this.#answers(host)).at(-1);
  }

  viewerOf(sessionId: string): Member<ViewerPeer> | undefined {
    return this.viewers().find(({ peer }) => findSession(peer, sessionId));
  }

  holderOf(leaseId: string): Member<ViewerPeer> | undefined {
    return this.viewers().find(({ peer }) =>
      peer.sessions.some((session) => session.leaseId === leaseId),
    );
  }

  liveHolderOf(leaseId: string): Member<ViewerPeer> | undefined {
    const holder = this.holderOf(leaseId);
    return holder && this.#answers(holder) ? holder : undefined;
  }

  viewerAt(viewerId: string, sessionId: string, attempt: number): Member<ViewerPeer> | undefined {
    return this.viewers().find(
      ({ peer }) => peer.id === viewerId && findSession(peer, sessionId)?.attempt === attempt,
    );
  }

  #answers({ connection, peer }: Member<Peer>): boolean {
    const pongAt = connection.automaticPongAt?.() ?? 0;
    const silentFor = this.#clock.now().getTime() - Math.max(peer.pingedAt, pongAt);
    if (silentFor <= SILENCE_LIMIT_MS) return true;
    connection.close(CLOSE.unresponsive.code, CLOSE.unresponsive.reason);
    return false;
  }
}
