import type { SecurityEvents } from "../support/security-events.ts";
import type { SignalingHub } from "./hub.ts";

export function withViewerAddress(
  hub: SignalingHub,
  events: SecurityEvents,
  clientAddress: (request: Request) => string,
): SignalingHub {
  return {
    ...hub,
    connect(request, peer) {
      if (peer.role !== "viewer") return hub.connect(request, peer);
      const address = events.loggableAddress(clientAddress(request));
      return hub.connect(request, address === undefined ? peer : { ...peer, address });
    },
  };
}
