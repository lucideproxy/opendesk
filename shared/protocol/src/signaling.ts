import * as v from "valibot";
import { EndCode, RejectCode, ServerErrorCode } from "./codes.ts";
import { Digest, Id, MachineName, MAX_MESSAGE_BYTES, PublicKey, Signature, Token } from "./ids.ts";
import { MaxHeight, MaxWidth } from "./picture-size.ts";
import { IceServers, Route } from "./routes.ts";

const Attempt = v.pipe(v.number(), v.integer(), v.minValue(1), v.maxValue(1_000_000));
const Sdp = v.pipe(v.string(), v.minLength(1), v.maxLength(65_536));

export const VideoRequest = v.object({
  codecs: v.pipe(v.array(v.picklist(["h264-high", "h264-baseline"])), v.minLength(1)),
  maxWidth: MaxWidth,
  maxHeight: MaxHeight,
  maxFps: v.pipe(v.number(), v.integer(), v.minValue(1), v.maxValue(240)),
  cursor: v.optional(v.picklist(["video", "local"])),
});
export type VideoRequest = v.InferOutput<typeof VideoRequest>;

export const Candidate = v.object({
  candidate: v.pipe(v.string(), v.maxLength(2048)),
  sdpMid: v.nullish(v.string()),
  sdpMLineIndex: v.nullish(v.number()),
  usernameFragment: v.nullish(v.string()),
});
export type Candidate = v.InferOutput<typeof Candidate>;

export const ServerReady = v.object({
  type: v.literal("server.ready"),
  role: v.picklist(["host", "viewer"]),
  machineId: Id,
  hostOnline: v.boolean(),
  routes: v.array(Route),
  routeTimeoutMs: v.pipe(v.number(), v.integer(), v.minValue(500), v.maxValue(60_000)),
  issuers: v.optional(v.array(PublicKey)),
});

export const ServerPresence = v.object({
  type: v.literal("server.presence"),
  hostOnline: v.boolean(),
});

export const ServerRevoked = v.object({
  type: v.literal("server.revoked"),
  issuer: PublicKey,
});

export const ServerDisconnect = v.object({ type: v.literal("server.disconnect") });

export const ServerError = v.object({
  type: v.literal("server.error"),
  code: ServerErrorCode,
  message: v.pipe(v.string(), v.maxLength(512)),
  sessionId: v.optional(Id),
  attempt: v.optional(Attempt),
});

export const SessionRequest = v.object({
  type: v.literal("session.request"),
  sessionId: Id,
  attempt: Attempt,
  route: Route,
  grant: Token,
  challenge: Digest,
  video: VideoRequest,
});

export const SignedInBrowser = v.object({
  key: PublicKey,
  label: MachineName,
  signedInAt: v.pipe(v.number(), v.integer(), v.minValue(0)),
});
export type SignedInBrowser = v.InferOutput<typeof SignedInBrowser>;

export const ForwardedSessionRequest = v.object({
  ...SessionRequest.entries,
  iceServers: v.optional(IceServers),
  browser: v.optional(SignedInBrowser),
});

export const SessionIce = v.object({
  type: v.literal("session.ice"),
  sessionId: Id,
  attempt: Attempt,
  route: Route,
  relayOnly: v.boolean(),
  iceServers: IceServers,
});

export const SessionOffer = v.object({
  type: v.literal("session.offer"),
  sessionId: Id,
  attempt: Attempt,
  sdp: Sdp,
  challenge: Digest,
  signature: Signature,
});

export const SessionAnswer = v.object({
  type: v.literal("session.answer"),
  sessionId: Id,
  attempt: Attempt,
  sdp: Sdp,
  signature: Signature,
});

export const SessionCandidate = v.object({
  type: v.literal("session.candidate"),
  sessionId: Id,
  attempt: Attempt,
  candidate: v.nullable(Candidate),
});

export const SessionReject = v.object({
  type: v.literal("session.reject"),
  sessionId: Id,
  attempt: Attempt,
  code: RejectCode,
});

export const SessionEnd = v.object({
  type: v.literal("session.end"),
  sessionId: Id,
  attempt: Attempt,
  code: EndCode,
});

export const FromServer = v.variant("type", [
  ServerReady,
  ServerPresence,
  ServerRevoked,
  ServerDisconnect,
  ServerError,
  SessionIce,
]);
export const FromViewer = v.variant("type", [
  SessionRequest,
  SessionAnswer,
  SessionCandidate,
  SessionEnd,
]);
export const FromHost = v.variant("type", [
  SessionOffer,
  SessionCandidate,
  SessionReject,
  SessionEnd,
]);
export const ToViewer = v.variant("type", [
  ServerReady,
  ServerPresence,
  ServerError,
  SessionIce,
  FromHost,
]);
export const ToHost = v.variant("type", [
  ServerReady,
  ServerRevoked,
  ServerDisconnect,
  ServerError,
  ForwardedSessionRequest,
  SessionAnswer,
  SessionCandidate,
  SessionEnd,
]);

export type FromServer = v.InferOutput<typeof FromServer>;
export type FromViewer = v.InferOutput<typeof FromViewer>;
export type FromHost = v.InferOutput<typeof FromHost>;
export type ToViewer = v.InferOutput<typeof ToViewer>;
export type ToHost = v.InferOutput<typeof ToHost>;
export type SignalingMessage = FromServer | ToHost | FromHost;

const encoder = new TextEncoder();

export function parseMessage<const S extends v.GenericSchema>(
  schema: S,
  text: string,
): v.InferOutput<S> | null {
  if (text.length > MAX_MESSAGE_BYTES || encoder.encode(text).length > MAX_MESSAGE_BYTES) {
    return null;
  }
  try {
    const result = v.safeParse(schema, JSON.parse(text));
    return result.success ? result.output : null;
  } catch {
    return null;
  }
}
