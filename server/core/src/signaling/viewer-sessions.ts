import type { FromHost, FromViewer } from "@dididesk/protocol";
import type { ViewerPeer, ViewerSession } from "./peers.ts";

const MAX_SESSIONS_PER_VIEWER = 2;

export function findSession(peer: ViewerPeer, id: string): ViewerSession | undefined {
  return peer.sessions.find((session) => session.id === id);
}

export function concernsSession(session: ViewerSession, message: FromHost | FromViewer): boolean {
  if (message.type === "session.enrolled") return true;
  if (message.type === "session.end" && message.code === "access-removed") return true;
  return message.attempt === session.attempt;
}

export function withSession(
  peer: ViewerPeer,
  session: ViewerSession,
): { peer: ViewerPeer; dropped: ViewerSession[] } {
  const others = peer.sessions.filter((other) => other.id !== session.id);
  const kept = others.slice(-(MAX_SESSIONS_PER_VIEWER - 1));
  const dropped = peer.sessions.filter((other) => !kept.includes(other));
  return { peer: { ...peer, sessions: [...kept, session] }, dropped };
}

export function withoutSession(peer: ViewerPeer, id: string): ViewerPeer {
  return { ...peer, sessions: peer.sessions.filter((session) => session.id !== id) };
}
