import {
  fingerprint as fingerprintOf,
  generateSigningKey,
  type Permission,
  signGrant,
  type SigningKey,
  signKeyProof,
} from "@dididesk/grants";
import { requireSecureContext } from "../secure-context.ts";
import { serverEndpoint } from "../server-url.ts";
import { type DeviceStore, IndexedDeviceStore } from "./device-store.ts";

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
  hostKey(machineId: string): Promise<string | null>;
  pinHostKey(machineId: string, hostKey: string): Promise<void>;
  unpinHostKey(machineId: string): Promise<void>;
}

export class StoredDevice implements Device {
  private constructor(
    readonly userId: string,
    readonly fingerprint: string,
    private readonly key: SigningKey,
    private readonly store: DeviceStore,
  ) {}

  static async create(userId: string, key: SigningKey, store: DeviceStore): Promise<StoredDevice> {
    return new StoredDevice(userId, await fingerprintOf(key.publicKey), key, store);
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

  hostKey(machineId: string): Promise<string | null> {
    return this.store.hostKey(this.userId, machineId);
  }

  pinHostKey(machineId: string, hostKey: string): Promise<void> {
    return this.store.pinHostKey(this.userId, machineId, hostKey);
  }

  unpinHostKey(machineId: string): Promise<void> {
    return this.store.unpinHostKey(this.userId, machineId);
  }
}

export async function openDevice(userId: string): Promise<Device> {
  requireSecureContext();
  const store = new IndexedDeviceStore();
  const key = await store.loadOrSaveKey(userId, await generateSigningKey());
  return StoredDevice.create(userId, key, store);
}
