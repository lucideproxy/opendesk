import { randomId, type SigningKey } from "@opendesk/grants";
import type { EndCode, Route, VideoRequest } from "@opendesk/protocol";
import { accessRemoved, OpenDeskError, RouteError, type TriedRoute } from "../errors.ts";
import { isAccessRemoval } from "../signaling/addressing.ts";
import { type ReadyMessage, Signaling } from "../signaling/signaling.ts";
import type { DataMeter } from "../stats/data-meter.ts";
import type { Timing } from "../timing.ts";
import type { Grant, GrantSource } from "./grant-source.ts";
import { Peer, type PeerHandlers } from "./peer.ts";
import { orderRoutes, recallRoute, rememberRoute } from "./route-order.ts";

export type ConnectionOptions = {
  serverUrl: string | URL;
  machineId: string;
  hostKey: string;
  sessionKey: SigningKey;
  grants: GrantSource;
  routes: readonly Route[] | undefined;
  unstable: Route | null;
  video: VideoRequest;
  timing: Timing;
  meter: DataMeter;
  handlers: PeerHandlers;
};

export type OpenConnection = { peer: Peer; route: Route; canControl: boolean };

export class Connection {
  private readonly sessionId = randomId();
  private readonly lifetime = new AbortController();
  private signaling: Signaling | null = null;
  private peer: Peer | null = null;
  private attempt = 0;

  constructor(private readonly options: ConnectionOptions) {}

  async open(onRoute: (route: Route) => void): Promise<OpenConnection> {
    const { machineId, routes, grants } = this.options;
    const { signaling, ready } = await this.reachServer();
    if (!ready.hostOnline) throw new OpenDeskError("host-offline", "The host is offline");
    const triedRoutes: TriedRoute[] = [];
    const remembered = recallRoute(machineId);
    const ordered = orderRoutes(ready.routes, routes, remembered);
    const { unstable } = this.options;
    if (unstable && ordered.includes(unstable)) {
      ordered.splice(ordered.indexOf(unstable), 1);
      ordered.push(unstable);
    }
    for (const route of ordered) {
      onRoute(route);
      const grant = await grants.get();
      this.lifetime.signal.throwIfAborted();
      signaling.throwIfClosed();
      const reason = await this.tryRoute(signaling, route, grant, ready.routeTimeoutMs);
      if (reason === null && this.peer) {
        if (route !== remembered) rememberRoute(machineId, route);
        return { peer: this.peer, route, canControl: grant.canControl };
      }
      if (reason !== null) triedRoutes.push({ route, reason });
    }
    throw new OpenDeskError("routes-failed", describeFailure(triedRoutes), { triedRoutes });
  }

  async readStats(): Promise<RTCStatsReport | null> {
    return this.peer?.readStats() ?? null;
  }

  end(code: EndCode): void {
    if (this.attempt > 0) {
      const { sessionId, attempt } = this;
      this.signaling?.send({ type: "session.end", sessionId, attempt, code });
    }
    this.lifetime.abort();
    this.peer?.dispose();
    this.signaling?.close();
  }

  private async reachServer(): Promise<{ signaling: Signaling; ready: ReadyMessage }> {
    const { serverUrl, machineId, grants, timing } = this.options;
    const { token } = await grants.get();
    this.lifetime.signal.throwIfAborted();
    const { readyTimeoutMs, pingIntervalMs } = timing;
    const signaling = new Signaling({
      serverUrl,
      machineId,
      grant: token,
      readyTimeoutMs,
      pingIntervalMs,
    });
    this.signaling = signaling;
    signaling.subscribe({
      message: (message) => {
        if (isAccessRemoval(message, this.sessionId)) signaling.close(accessRemoved());
      },
      closed: () => undefined,
    });
    return { signaling, ready: await signaling.ready() };
  }

  private async tryRoute(
    signaling: Signaling,
    route: Route,
    grant: Grant,
    routeTimeoutMs: number,
  ): Promise<TriedRoute["reason"] | null> {
    this.attempt += 1;
    const { machineId, hostKey, sessionKey, video, timing, meter, handlers } = this.options;
    const peer = new Peer({
      signaling,
      machineId,
      hostKey,
      sessionId: this.sessionId,
      sessionKey,
      attempt: this.attempt,
      route,
      grant: grant.token,
      video,
      routeTimeoutMs,
      disconnectGraceMs: timing.disconnectGraceMs,
      endReasonGraceMs: timing.endReasonGraceMs,
      meter,
      handlers,
    });
    this.peer = peer;
    try {
      await peer.connected();
      return null;
    } catch (error) {
      if (error instanceof RouteError) return error.reason;
      throw error;
    }
  }
}

function describeFailure(tried: readonly TriedRoute[]): string {
  if (tried.length === 0) return "The server offered no route this viewer may use";
  const details = tried.map(({ route, reason }) => `${route} (${reason})`).join(", ");
  return `No route to the host worked: ${details}`;
}
