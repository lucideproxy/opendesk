import { OpenDeskError } from "@opendesk/client";
import { type Device, openDevice } from "@opendesk/client/device";
import { type HostSignIn, type PairedMachine, prepareHostSignIn } from "@opendesk/client/pairing";
import type { Machine } from "@opendesk/protocol";
import type { GetGrant } from "@opendesk/react";
import { registerDevice } from "./api/devices.ts";
import { confirmSession } from "./api/session-check.ts";
import { browserLabel } from "./lib/browser-label.ts";
import { type ErrorMessages, withReadableErrors } from "./sdk-errors.ts";

export { fingerprint as keyFingerprint } from "@opendesk/grants";
export type { PairedMachine };

export type Login = { sessionId: string; userId: string };

export type Pairing = { machine: PairedMachine; fingerprint: string };

export type ViewerCredentials = { hostKey: string; getGrant: GetGrant };

const EXPIRED =
  "This sign-in link has expired. Choose Sign In again on the computer you want to add.";
const PAIRING_MESSAGES: ErrorMessages = {
  "server-outdated": "Update the server and dashboard before adding a computer.",
  "invalid-code":
    "This sign-in link is invalid. Choose Sign In again on the computer you want to add.",
  "proof-failed": "We couldn't verify this computer. Start again from the app on that computer.",
  "pairing-not-found": EXPIRED,
  "pairing-expired": EXPIRED,
  "pairing-claimed":
    "This link was already used. If it wasn't you, remove access in the computer's settings.",
  unauthorized: "Your session ended. Sign in again to continue.",
};

const registrations = new Map<string, Promise<Device>>();

async function register(userId: string): Promise<Device> {
  const device = await withReadableErrors(() => openDevice(userId), {});
  const proof = await device.proveKey(window.location.origin);
  await registerDevice(proof, browserLabel(navigator.userAgent, navigator.maxTouchPoints), userId);
  return device;
}

export function registerBrowser({ sessionId, userId }: Login): Promise<Device> {
  let registration = registrations.get(sessionId);
  if (!registration) {
    registration = register(userId);
    registrations.set(sessionId, registration);
    registration.catch(() => registrations.delete(sessionId));
  }
  return registration;
}

async function authorize<T>(work: () => Promise<T>): Promise<T> {
  return withReadableErrors(async () => {
    try {
      return await work();
    } catch (cause) {
      if (cause instanceof OpenDeskError && cause.code === "unauthorized") await confirmSession();
      throw cause;
    }
  }, PAIRING_MESSAGES);
}

export function previewHost(
  userId: string,
  fragment: string,
  retryable: () => void,
): Promise<HostSignIn> {
  return authorize(async () => {
    try {
      return await prepareHostSignIn({ serverUrl: window.location.origin, fragment, userId });
    } catch (error) {
      if (
        error instanceof OpenDeskError &&
        ["rate-limited", "server-unreachable", "server-error"].includes(error.code)
      ) {
        retryable();
      }
      throw error;
    }
  });
}

export async function addComputer(login: Login, pending: HostSignIn): Promise<Pairing> {
  const device = await registerBrowser(login);
  const machine = await authorize(() => pending.approve(device.publicKey));
  return { machine, fingerprint: device.fingerprint };
}

export async function viewerCredentials(
  login: Login,
  { id: machineId, hostKey }: Machine,
): Promise<ViewerCredentials> {
  const device = await registerBrowser(login);
  return {
    hostKey,
    getGrant: ({ viewerKey }) => device.signGrant({ machineId, viewerKey }),
  };
}
