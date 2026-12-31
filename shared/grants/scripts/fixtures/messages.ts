import {
  type ControlFromHost,
  type ControlFromViewer,
  MAX_ICE_URLS,
  type SignalingMessage,
} from "@opendesk/protocol";
import { signDescription, signGrant } from "../../src/index.ts";
import * as ids from "./identities.ts";

type Case = { name: string; to: "host" | "viewer"; message: unknown };

const video = {
  codecs: ["h264-high" as const, "h264-baseline" as const],
  maxWidth: 1920,
  maxHeight: 1080,
  maxFps: 60,
  cursor: "local" as const,
};
const iceServers = [
  { urls: ["stun:stun.example.com:3478"] },
  { urls: ["turns:turn.example.com:443?transport=tcp"], username: "user", credential: "secret" },
];

const stunUrls = (count: number) =>
  Array.from({ length: count }, (_, index) => `stun:stun-${index}.example.com`);

export async function buildSignalingFixtures() {
  const grant = await signGrant(
    ids.device.key,
    { sub: "user-1", aud: ids.MACHINE_ID, vk: ids.viewer.publicKey, perm: ["view", "control"] },
    { now: ids.NOW, id: ids.TOKEN_ID },
  );
  const description = {
    machineId: ids.MACHINE_ID,
    sessionId: ids.SESSION_ID,
    attempt: 1,
    challenge: ids.CHALLENGE,
    sdp: ids.SDP,
  };
  const offer = await signDescription(ids.host.key, { kind: "offer", ...description });
  const answer = await signDescription(ids.viewer.key, { kind: "answer", ...description });
  const session = { sessionId: ids.SESSION_ID };
  const ready = {
    type: "server.ready" as const,
    machineId: ids.MACHINE_ID,
    hostOnline: true,
    routes: ["cloudflare" as const, "coturn" as const, "direct" as const],
    routeTimeoutMs: 4000,
  };
  const request = {
    type: "session.request" as const,
    ...session,
    attempt: 1,
    route: "cloudflare" as const,
    grant,
    challenge: ids.CHALLENGE,
    video,
  };
  const browser = {
    key: ids.device.publicKey,
    label: "Chrome on Android",
    signedInAt: ids.NOW.getTime(),
  };
  const candidate = {
    candidate: "candidate:1 1 udp 2130706431 192.0.2.1 50000 typ host",
    sdpMid: "0",
    sdpMLineIndex: 0,
    usernameFragment: "abcd",
  };
  const toHost: SignalingMessage[] = [
    { ...ready, role: "host", issuers: [ids.device.publicKey, ids.project.publicKey] },
    { type: "server.revoked", issuer: ids.device.publicKey },
    { type: "server.disconnect" },
    { type: "server.error", code: "relay-limit", message: "relay limit reached", ...session },
    { ...request, iceServers },
    { ...request, iceServers: [{ urls: stunUrls(MAX_ICE_URLS) }] },
    { ...request, iceServers, browser },
    { type: "session.answer", ...session, attempt: 1, sdp: ids.SDP, signature: answer },
    { type: "session.candidate", ...session, attempt: 1, candidate },
    { type: "session.end", ...session, attempt: 1, code: "viewer-left" },
  ];
  const toViewer: SignalingMessage[] = [
    { ...ready, role: "viewer" },
    { type: "server.presence", hostOnline: false },
    {
      type: "session.ice",
      ...session,
      attempt: 1,
      route: "cloudflare",
      relayOnly: true,
      iceServers,
    },
    {
      type: "session.offer",
      ...session,
      attempt: 1,
      sdp: ids.SDP,
      challenge: ids.CHALLENGE,
      signature: offer,
    },
    { type: "session.candidate", ...session, attempt: 1, candidate: null },
    { type: "session.reject", ...session, attempt: 1, code: "busy" },
    { type: "session.end", ...session, attempt: 1, code: "access-removed" },
    {
      type: "server.error",
      code: "route-unavailable",
      message: "this route is not available",
      ...session,
      attempt: 1,
    },
  ];
  const invalid: Case[] = [
    { name: "unknown type", to: "host", message: { type: "session.unknown", ...session } },
    {
      name: "missing session",
      to: "host",
      message: { type: "session.end", attempt: 1, code: "viewer-left" },
    },
    {
      name: "end without an attempt",
      to: "host",
      message: { type: "session.end", ...session, code: "viewer-left" },
    },
    {
      name: "error with a zero attempt",
      to: "viewer",
      message: { type: "server.error", code: "relay-limit", message: "", ...session, attempt: 0 },
    },
    { name: "zero attempt", to: "host", message: { ...request, attempt: 0 } },
    { name: "fractional attempt", to: "host", message: { ...request, attempt: 1.5 } },
    { name: "unknown route", to: "host", message: { ...request, route: "carrier-pigeon" } },
    {
      name: "unknown cursor mode",
      to: "host",
      message: { ...request, video: { ...video, cursor: "none" } },
    },
    {
      name: "too many ICE addresses in one server",
      to: "host",
      message: { ...request, iceServers: [{ urls: stunUrls(MAX_ICE_URLS + 1) }] },
    },
    {
      name: "too many ICE addresses across servers",
      to: "host",
      message: {
        ...request,
        iceServers: [{ urls: stunUrls(MAX_ICE_URLS) }, { urls: stunUrls(1) }],
      },
    },
    {
      name: "too many ICE servers without addresses",
      to: "host",
      message: {
        ...request,
        iceServers: Array.from({ length: MAX_ICE_URLS + 1 }, () => ({ urls: [] })),
      },
    },
    {
      name: "signed-in browser without a label",
      to: "host",
      message: { ...request, browser: { key: browser.key, signedInAt: browser.signedInAt } },
    },
    {
      name: "signed-in browser without its key",
      to: "host",
      message: {
        ...request,
        browser: { label: browser.label, signedInAt: browser.signedInAt },
      },
    },
    {
      name: "signed-in browser with a fractional time",
      to: "host",
      message: { ...request, browser: { ...browser, signedInAt: 1.5 } },
    },
    { name: "malformed grant", to: "host", message: { ...request, grant: "nope" } },
    { name: "short challenge", to: "host", message: { ...request, challenge: "abc" } },
    {
      name: "short session id",
      to: "viewer",
      message: { type: "session.reject", sessionId: "short", attempt: 1, code: "busy" },
    },
    {
      name: "unknown reject code",
      to: "viewer",
      message: { type: "session.reject", ...session, attempt: 1, code: "x" },
    },
    {
      name: "key with stray bits",
      to: "host",
      message: { type: "server.revoked", issuer: `${ids.device.publicKey.slice(0, -1)}F` },
    },
    {
      name: "revoked key without an issuer",
      to: "host",
      message: { type: "server.revoked" },
    },
    {
      name: "message meant for hosts",
      to: "viewer",
      message: { type: "server.revoked", issuer: ids.device.publicKey },
    },
    { name: "not an object", to: "viewer", message: "session.reject" },
  ];
  return { toHost, toViewer, invalid };
}

function claimPngSize(image: string, width: number, height: number): string {
  const bytes = Uint8Array.fromBase64(image);
  const header = new DataView(bytes.buffer);
  header.setUint32(16, width);
  header.setUint32(20, height);
  return bytes.toBase64();
}

const cursorShape = {
  type: "cursor-shape" as const,
  id: 3,
  width: 17,
  height: 23,
  hotspotX: 4,
  hotspotY: 4.5,
  image:
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
};

export function buildControlFixtures() {
  const fromViewer: ControlFromViewer[] = [
    { type: "key", code: "KeyA", down: true },
    { type: "text", text: "Zoë 👋🏽" },
    { type: "button", button: 0, down: true, x: 32768, y: 16384 },
    { type: "button", button: 2, down: false },
    { type: "wheel", dx: 0, dy: -120.5 },
    { type: "release" },
    { type: "settings", maxKbps: 20000, maxFps: 60 },
    {
      type: "settings",
      maxKbps: 50000,
      maxFps: 120,
      size: { maxWidth: 1920, maxHeight: 1080, keep: true },
    },
    { type: "viewport", width: 390, height: 844 },
    { type: "viewport", width: 16384, height: 1 },
    { type: "sound", on: true },
    { type: "ping", id: 7, time: 1234.5 },
  ];
  const fromHost: ControlFromHost[] = [
    { type: "display", width: 1920, height: 1080 },
    { type: "pong", id: 7, time: 1234.5 },
    { type: "stats", fps: 59.9, kbps: 18000, encodeMs: 4.2 },
    { type: "notice", code: "screen-permission-missing" },
    cursorShape,
    { type: "cursor", mode: "shape", id: 3, displayWidth: 1512 },
    { type: "cursor", mode: "hidden" },
    { type: "cursor", mode: "video" },
  ];
  const invalidFromViewer = [
    { type: "key", code: "Key A", down: true },
    { type: "key", code: "KeyA" },
    { type: "text", text: "" },
    { type: "text", text: "one\ntwo" },
    { type: "text", text: "a".repeat(257) },
    { type: "button", button: 9, down: true },
    { type: "button", button: 0, down: true, x: 70000, y: 0 },
    { type: "wheel", dx: "1", dy: 0 },
    { type: "settings", maxKbps: 1, maxFps: 60 },
    { type: "settings", maxKbps: 8000, maxFps: 60, size: { maxWidth: 1920, keep: true } },
    {
      type: "settings",
      maxKbps: 8000,
      maxFps: 60,
      size: { maxWidth: 10, maxHeight: 1080, keep: false },
    },
    { type: "viewport", width: 0, height: 844 },
    { type: "viewport", width: 390, height: 16385 },
    { type: "viewport", width: 390.5, height: 844 },
    { type: "viewport", width: 390 },
    { type: "sound" },
    { type: "sound", on: 1 },
    { type: "display", width: 1, height: 1 },
  ];
  const invalidFromHost = [
    { type: "cursor", mode: "shape", displayWidth: 1512 },
    { type: "cursor", mode: "shape", id: 3 },
    { type: "cursor", mode: "shape", id: 3, displayWidth: 0 },
    { type: "cursor", mode: "local" },
    { type: "cursor", mode: "shape", id: -1, displayWidth: 1512 },
    { ...cursorShape, width: 0 },
    { ...cursorShape, hotspotX: -1 },
    { ...cursorShape, image: "R0lGODlhAQABAAAAACw=" },
    { ...cursorShape, image: `iVBORw0KGgo${"A".repeat(49_152)}` },
    { ...cursorShape, image: `iVBORw0KGgo${"A".repeat(85)}` },
    { ...cursorShape, image: claimPngSize(cursorShape.image, 1025, 1) },
    { ...cursorShape, image: claimPngSize(cursorShape.image, 1, 16_000) },
    { ...cursorShape, image: claimPngSize(cursorShape.image, 0, 1) },
    { type: "key", code: "KeyA", down: true },
  ];
  return { fromViewer, fromHost, invalidFromViewer, invalidFromHost };
}
