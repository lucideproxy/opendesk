import {
  type FromHost,
  type FromViewer,
  isRelayRoute,
  type Route,
  type ServerErrorCode,
  type SessionRequest as SessionRequestSchema,
} from "@opendesk/protocol";
import type * as v from "valibot";
import type { RateLimiter } from "../limits/limiter.ts";
import { describeError } from "../support/log.ts";
import type { SecurityEvents } from "../support/security-events.ts";
import type { Vouching } from "./admission.ts";
import type { Member, RoomMembers } from "./members.ts";
import { send, sendError } from "./outbox.ts";
import type { ViewerPeer } from "./peers.ts";
import { type LeaseServices, RelayLeases, type WakeAt } from "./relay-leases.ts";
import { concernsSession, findSession, withoutSession, withSession } from "./viewer-sessions.ts";

export type SessionServices = LeaseServices & {
  routes: readonly Route[];
  limiter: RateLimiter;
  events: SecurityEvents;
  confirmGrant: (viewer: ViewerPeer, grant: string) => Promise<Vouching | null>;
};
type Refusal = ServerErrorCode | "unauthorized";
type SessionRequest = v.InferOutput<typeof SessionRequestSchema>;

export class RoomSessions {
  readonly #services: SessionServices;
  readonly #members: RoomMembers;
  readonly #leases: RelayLeases;

  constructor(services: SessionServices, members: RoomMembers, wakeAt: WakeAt) {
    this.#services = services;
    this.#members = members;
    this.#leases = new RelayLeases(services, wakeAt);
  }

  async handleHost(message: FromHost): Promise<void> {
    const viewer = this.#members.viewerOf(message.sessionId);
    const session = viewer && findSession(viewer.peer, message.sessionId);
    if (!session || !concernsSession(session, message)) return;
    send(viewer.connection, message);
    if (message.type === "session.end" || message.type === "session.reject") {
      await this.#end(viewer, message.sessionId);
    }
  }

  async handleViewer(viewer: Member<ViewerPeer>, message: FromViewer): Promise<void> {
    if (message.type === "session.request") {
      await this.#open(viewer, message);
      return;
    }
    const session = findSession(viewer.peer, message.sessionId);
    if (!session || !concernsSession(session, message)) return;
    const host = this.#members.liveHost();
    if (host) send(host.connection, message);
    if (message.type === "session.end") await this.#end(viewer, message.sessionId);
  }

  async releaseAll(peer: ViewerPeer): Promise<void> {
    const host = this.#members.liveHost();
    if (host) {
      for (const { id, attempt, project } of peer.sessions) {
        if (!project) continue;
        const active = this.#members.viewerOf(id);
        if (active && active.peer.id !== peer.id) continue;
        send(host.connection, { type: "session.end", sessionId: id, attempt, code: "viewer-left" });
      }
    }
    await Promise.all(peer.sessions.map(({ leaseId }) => this.#release(leaseId)));
  }

  async renewLeases(machineId: string): Promise<void> {
    try {
      const isHeld = (leaseId: string) => this.#members.liveHolderOf(leaseId) !== undefined;
      const exhausted = await this.#leases.renewDue(machineId, isHeld);
      await Promise.all(exhausted.map((leaseId) => this.#cutOff(leaseId)));
      await this.#leases.scheduleNext(machineId);
    } catch (error) {
      const message = "renewing relay leases failed";
      this.#services.log({ level: "error", message, machineId, error: describeError(error) });
      await this.#leases.retryLater(machineId);
    }
  }

  async #open({ connection, peer }: Member<ViewerPeer>, request: SessionRequest): Promise<void> {
    const { sessionId, attempt } = request;
    const owner = this.#members.viewerOf(sessionId);
    const ownedByAnother = owner !== undefined && owner.peer.id !== peer.id;
    const current = findSession(peer, sessionId);
    if (ownedByAnother || (current && attempt <= current.attempt)) {
      sendError(connection, "bad-message", request);
      return;
    }
    const reservation = { id: sessionId, attempt, leaseId: null };
    const { peer: reserved, dropped } = withSession(peer, reservation);
    connection.savePeer(reserved);
    await Promise.all([
      this.#start(reserved, request),
      ...dropped.map(({ leaseId }) => this.#release(leaseId)),
    ]);
  }

  async #start(reserved: ViewerPeer, request: SessionRequest): Promise<void> {
    const refusal = await this.#offerRoute(reserved, request).catch((error: unknown): Refusal => {
      const message = "answering a session request failed";
      const { machineId } = reserved;
      this.#services.log({ level: "error", message, machineId, error: describeError(error) });
      return "internal";
    });
    if (!refusal) return;
    const viewer = this.#members.viewerAt(reserved.id, request.sessionId, request.attempt);
    if (!viewer) return;
    viewer.connection.savePeer(withoutSession(viewer.peer, request.sessionId));
    if (refusal === "unauthorized") {
      const { sessionId, attempt } = request;
      send(viewer.connection, { type: "session.reject", sessionId, attempt, code: refusal });
    } else {
      sendError(viewer.connection, refusal, request);
    }
  }

  async #offerRoute(peer: ViewerPeer, request: SessionRequest): Promise<Refusal | null> {
    const { id: viewerId, machineId, accountHash, userHash } = peer;
    const { sessionId, attempt, route } = request;
    if (!this.#members.liveHost()) return "host-offline";
    if (!this.#services.routes.includes(route)) return "route-unavailable";
    if (!(await this.#mayRequest(machineId, userHash))) return "rate-limited";
    const vouching = await this.#services.confirmGrant(peer, request.grant);
    if (!vouching) return "unauthorized";
    const issued = await this.#leases.issue({
      route,
      machineId,
      accountHash,
      userHash,
      guardKeys: peer.guardKeys,
    });
    if (issued === "relay-limit") {
      this.#services.events.record({
        event: "session.relay-limit",
        route,
        userHash,
        accountHash,
        source: userHash,
      });
    }
    if (typeof issued === "string") return issued;

    const { iceServers, leaseId } = issued;
    const viewer = this.#members.viewerAt(viewerId, sessionId, attempt);
    const host = this.#members.liveHost();
    if (!viewer || !host) {
      await this.#release(leaseId);
      return viewer ? "host-offline" : null;
    }
    viewer.connection.savePeer(
      withSession(viewer.peer, {
        id: sessionId,
        attempt,
        leaseId,
        ...(vouching.browser === null && { project: true }),
      }).peer,
    );
    const relayOnly = isRelayRoute(route);
    const offered = { sessionId, attempt, route, relayOnly, iceServers };
    send(viewer.connection, { type: "session.ice", ...offered });
    const { browser } = vouching;
    send(host.connection, { ...request, iceServers, ...(browser && { browser }) });
    const event = "session.route-issued";
    this.#services.events.record({ event, route, userHash, accountHash, source: userHash });
    return null;
  }

  async #mayRequest(machineId: string, userHash: string): Promise<boolean> {
    const allowed = await Promise.all(
      [`user:${userHash}`, `machine:${machineId}`].map((key) =>
        this.#services.limiter.consume("session-request", key),
      ),
    );
    return allowed.every(Boolean);
  }

  async #end({ connection, peer }: Member<ViewerPeer>, sessionId: string): Promise<void> {
    const session = findSession(peer, sessionId);
    if (!session) return;
    connection.savePeer(withoutSession(peer, sessionId));
    await this.#release(session.leaseId);
  }

  async #cutOff(leaseId: string): Promise<void> {
    const viewer = this.#members.holderOf(leaseId);
    const session = viewer?.peer.sessions.find((held) => held.leaseId === leaseId);
    if (viewer && session) {
      const { id: sessionId, attempt } = session;
      viewer.connection.savePeer(withoutSession(viewer.peer, sessionId));
      const { userHash, accountHash } = viewer.peer;
      this.#services.events.record({
        event: "session.relay-limit",
        userHash,
        accountHash,
        source: userHash,
      });
      sendError(viewer.connection, "relay-limit", { sessionId, attempt });
      const host = this.#members.liveHost();
      const end = { type: "session.end", sessionId, attempt, code: "route-failed" } as const;
      if (host) send(host.connection, end);
    }
    await this.#release(leaseId);
  }

  async #release(leaseId: string | null): Promise<void> {
    if (leaseId !== null) await this.#leases.release(leaseId);
  }
}
