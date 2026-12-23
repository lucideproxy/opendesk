import {
  deriveRecoveryKeys,
  generateSigningKey,
  randomChallenge,
  randomId,
  type RecoveryKeys,
  signEnrollment,
  verifyEnrolled,
} from "@dididesk/grants";
import {
  decodeRecoveryCode,
  type FromHost,
  type Route,
  type ServerErrorCode,
  type ToViewer,
  type VideoRequest,
} from "@dididesk/protocol";
import { accessRemoved, DidideskError } from "../errors.ts";
import { type Address, isAccessRemoval, isAddressedTo } from "../signaling/addressing.ts";
import { Signaling } from "../signaling/signaling.ts";
import type { Device } from "./device.ts";

const ANSWER_TIMEOUT_MS = 15_000;
const PLACEHOLDER_VIDEO: VideoRequest = {
  codecs: ["h264-high", "h264-baseline"],
  maxWidth: 1280,
  maxHeight: 720,
  maxFps: 30,
};

type Enrolled = Extract<FromHost, { type: "session.enrolled" }>;
type Refusal = { refusedRoute: ServerErrorCode };

export type EnrollOptions = {
  device: Device;
  serverUrl: string | URL;
  machineId: string;
  recoveryCode: string;
  label: string;
};

export async function enrollDevice(options: EnrollOptions): Promise<{ hostKey: string }> {
  const { device, serverUrl, machineId } = options;
  const secret = decodeRecoveryCode(options.recoveryCode);
  if (!secret) throw new DidideskError("invalid-code", "The recovery code is not complete");
  const recovery = await deriveRecoveryKeys(secret, machineId);
  const { publicKey: viewerKey } = await generateSigningKey();
  const grant = await device.signGrant({ machineId, viewerKey });
  const signaling = new Signaling({
    serverUrl,
    machineId,
    grant,
    readyTimeoutMs: ANSWER_TIMEOUT_MS,
    pingIntervalMs: ANSWER_TIMEOUT_MS,
  });
  try {
    const { hostKey, proof } = await requestEnrollment(signaling, grant, recovery, options);
    const claim = { machineId, hostKey, deviceKey: device.publicKey };
    if (!(await verifyEnrolled(recovery.macKey, claim, proof))) {
      throw new DidideskError("tampered", "The host did not prove it knows the recovery code");
    }
    await device.pinHostKey(machineId, hostKey);
    return { hostKey };
  } finally {
    signaling.close();
  }
}

async function requestEnrollment(
  signaling: Signaling,
  grant: string,
  { signingKey }: RecoveryKeys,
  { device, machineId, label }: EnrollOptions,
): Promise<Enrolled> {
  const ready = await signaling.ready();
  if (!ready.hostOnline) throw new DidideskError("host-offline", "The host is offline");
  const enrollment = await signEnrollment(signingKey, {
    aud: machineId,
    dk: device.publicKey,
    label,
  });
  const sessionId = randomId();
  const challenge = randomChallenge();
  let attempt = 0;
  for (const route of cheapestFirst(ready.routes)) {
    attempt += 1;
    const answer = waitForAnswer(signaling, { sessionId, attempt });
    signaling.send({
      type: "session.request",
      sessionId,
      attempt,
      route,
      grant,
      challenge,
      video: PLACEHOLDER_VIDEO,
      enrollment,
    });
    const result = await answer;
    if ("refusedRoute" in result) continue;
    signaling.send({ type: "session.end", sessionId, attempt, code: "viewer-left" });
    return result;
  }
  throw new DidideskError("routes-failed", "The server offered no route to the host");
}

function cheapestFirst(routes: readonly Route[]): Route[] {
  return routes.toSorted((a, b) => Number(b === "direct") - Number(a === "direct"));
}

function waitForAnswer(signaling: Signaling, address: Address): Promise<Enrolled | Refusal> {
  return new Promise((resolve, reject) => {
    const settle = (finish: () => void) => {
      clearTimeout(timer);
      unsubscribe();
      finish();
    };
    const fail = (error: DidideskError) => settle(() => reject(error));
    const timer = setTimeout(
      () => fail(new DidideskError("timeout", "The host did not answer the recovery code")),
      ANSWER_TIMEOUT_MS,
    );
    const unsubscribe = signaling.subscribe({
      closed: fail,
      message: (message) => {
        const result = readAnswer(message, address);
        if (result instanceof DidideskError) fail(result);
        else if (result) settle(() => resolve(result));
      },
    });
  });
}

function readAnswer(
  message: ToViewer,
  address: Address,
): Enrolled | Refusal | DidideskError | null {
  if (isAccessRemoval(message, address.sessionId)) return accessRemoved();
  if (!isAddressedTo(message, address)) return null;
  switch (message.type) {
    case "session.enrolled":
      return message;
    case "session.reject":
      return new DidideskError(message.code, `The host refused the enrollment: ${message.code}`);
    case "session.end":
      return new DidideskError("connection-lost", "The host ended the enrollment");
    case "server.presence":
      return message.hostOnline ? null : new DidideskError("host-offline", "The host is offline");
    case "server.error":
      return readServerError(message.code, message.message);
    case "server.ready":
    case "session.ice":
    case "session.offer":
    case "session.candidate":
      return null;
  }
}

function readServerError(code: ServerErrorCode, message: string): Refusal | DidideskError {
  switch (code) {
    case "route-unavailable":
    case "relay-limit":
      return { refusedRoute: code };
    case "host-offline":
    case "rate-limited":
      return new DidideskError(code, message);
    case "bad-message":
    case "internal":
      return new DidideskError("server-error", message);
  }
}
