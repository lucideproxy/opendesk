import type { SignedInBrowser } from "@opendesk/protocol";

export type ViewerSession = { id: string; attempt: number; leaseId: string | null };

type PeerBase = { id: string; machineId: string; ready: boolean };
export type HostPeer = PeerBase & {
  role: "host";
  pingedAt: number;
  revokedBeforeReady: string[];
  disconnectBeforeReady: boolean;
};
export type ViewerPeer = PeerBase & {
  role: "viewer";
  issuer: string;
  browser: SignedInBrowser | null;
  userHash: string;
  accountHash: string;
  sessions: ViewerSession[];
};
export type Peer = HostPeer | ViewerPeer;

export type RoomConnection = {
  readonly peer: Peer;
  savePeer(peer: Peer): void;
  send(text: string): void;
  close(code: number, reason: string): void;
  automaticPongAt?(): number | null;
};
