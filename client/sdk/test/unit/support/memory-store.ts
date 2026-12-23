import type { SigningKey } from "@dididesk/grants";
import type { DeviceStore } from "../../../src/device/device-store.ts";

export class MemoryStore implements DeviceStore {
  readonly pinned = new Map<string, string>();

  loadOrSaveKey(_userId: string, candidate: SigningKey): Promise<SigningKey> {
    return Promise.resolve(candidate);
  }

  hostKey(userId: string, machine: string): Promise<string | null> {
    return Promise.resolve(this.pinned.get(`${userId}/${machine}`) ?? null);
  }

  pinHostKey(userId: string, machine: string, key: string): Promise<void> {
    this.pinned.set(`${userId}/${machine}`, key);
    return Promise.resolve();
  }

  unpinHostKey(userId: string, machine: string): Promise<void> {
    this.pinned.delete(`${userId}/${machine}`);
    return Promise.resolve();
  }
}
