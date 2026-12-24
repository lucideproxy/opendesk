import type { Peer } from "@opendesk/server";

const PEER_HEADER = "x-opendesk-peer";

export function withPeer(request: Request, peer: Peer): Request {
  const encoded = encodeURIComponent(JSON.stringify(peer));
  const headers = new Headers({ upgrade: "websocket", [PEER_HEADER]: encoded });
  return new Request(request.url, { headers });
}

export function readPeer(request: Request): Peer {
  const header = request.headers.get(PEER_HEADER);
  if (header === null) throw new Error("the room was called without a peer");
  return JSON.parse(decodeURIComponent(header)) as Peer;
}
