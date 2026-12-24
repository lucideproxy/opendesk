import {
  fingerprint as fingerprintOf,
  generateSigningKey,
  type Permission,
  signGrant,
  type SigningKey,
  signKeyProof,
} from "@opendesk/grants";
import { requireSecureContext } from "../secure-context.ts";
import { serverEndpoint } from "../server-url.ts";
import { loadOrSaveKey } from "./device-store.ts";

export type DeviceGrantRequest = {
  machineId: string;
  viewerKey: string;
  permissions?: readonly Permission[] | undefined;
};

export interface Device {
  readonly userId: string;
  readonly publicKey: string;
  readonly fingerprint: string;
  signGrant(request: DeviceGrantRequest): Promise<string>;
  proveKey(serverUrl: string | URL): Promise<string>;
}

export class StoredDevice implements Device {
  private constructor(
    readonly userId: string,
    readonly fingerprint: string,
    private readonly key: SigningKey,
  ) {}

  static async create(userId: string, key: SigningKey): Promise<StoredDevice> {
    return new StoredDevice(userId, await fingerprintOf(key.publicKey), key);
  }

  get publicKey(): string {
    return this.key.publicKey;
  }

  signGrant({ machineId, viewerKey, permissions }: DeviceGrantRequest): Promise<string> {
    return signGrant(this.key, {
      sub: this.userId,
      aud: machineId,
      vk: viewerKey,
      perm: [...(permissions ?? (["view", "control"] as const))],
    });
  }

  async proveKey(serverUrl: string | URL): Promise<string> {
    return signKeyProof(this.key, serverEndpoint(serverUrl, "").origin);
  }
}

export async function openDevice(userId: string): Promise<Device> {
  requireSecureContext();
  return StoredDevice.create(userId, await loadOrSaveKey(userId, await generateSigningKey()));
}
