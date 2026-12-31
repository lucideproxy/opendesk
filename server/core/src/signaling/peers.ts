import type { FormFactor } from "@opendesk/protocol";

export type ViewerSession = {
  id: string;
  attempt: number;
  leaseId: string | null;
  project?: boolean;
};

type PeerBase = { id: string; machineId: string; ready: boolean; pingedAt: number };
export type HostPeer = PeerBase & {
  role: "host";
  revokedBeforeReady: string[];
  disconnectBeforeReady: boolean;
  formFactor?: FormFactor;
};
export type ViewerPeer = PeerBase & {
  role: "viewer";
  issuer: string;
  userHash: string;
  accountHash: string;
  address?: string;
  guardKeys?: string[];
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
