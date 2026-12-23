import type { SigningKey } from "@dididesk/grants";
import { PublicKey } from "@dididesk/protocol";
import { is } from "valibot";
import { DidideskError } from "../errors.ts";

const DATABASE = "dididesk";
const VERSION = 1;
const DEVICES = "devices";
const HOSTS = "hosts";

export interface DeviceStore {
  loadOrSaveKey(userId: string, candidate: SigningKey): Promise<SigningKey>;
  hostKey(userId: string, machineId: string): Promise<string | null>;
  pinHostKey(userId: string, machineId: string, hostKey: string): Promise<void>;
  unpinHostKey(userId: string, machineId: string): Promise<void>;
}

function storageError(cause: unknown): DidideskError {
  return new DidideskError("storage-unavailable", "This browser cannot store device keys", {
    cause,
  });
}

function isSigningKey(value: unknown): value is SigningKey {
  return (
    typeof value === "object" &&
    value !== null &&
    "publicKey" in value &&
    is(PublicKey, value.publicKey) &&
    "privateKey" in value &&
    value.privateKey instanceof CryptoKey
  );
}

function openDatabase(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DATABASE, VERSION);
    request.addEventListener("upgradeneeded", () => {
      request.result.createObjectStore(DEVICES);
      request.result.createObjectStore(HOSTS);
    });
    request.addEventListener("success", () => {
      const database = request.result;
      database.addEventListener("versionchange", () => database.close());
      resolve(database);
    });
    request.addEventListener("error", () => reject(storageError(request.error)));
  });
}

async function transact<Result>(
  storeName: string,
  mode: IDBTransactionMode,
  work: (store: IDBObjectStore, finish: (result: Result) => void) => void,
): Promise<Result> {
  let database: IDBDatabase;
  try {
    database = await openDatabase();
  } catch (error) {
    throw error instanceof DidideskError ? error : storageError(error);
  }
  try {
    return await new Promise<Result>((resolve, reject) => {
      const transaction = database.transaction(storeName, mode);
      const fail = () => reject(storageError(transaction.error));
      transaction.addEventListener("abort", fail);
      transaction.addEventListener("error", fail);
      work(transaction.objectStore(storeName), (result) => {
        transaction.addEventListener("complete", () => resolve(result));
      });
    });
  } finally {
    database.close();
  }
}

export class IndexedDeviceStore implements DeviceStore {
  loadOrSaveKey(userId: string, candidate: SigningKey): Promise<SigningKey> {
    return transact(DEVICES, "readwrite", (store, finish) => {
      const request = store.get(userId);
      request.addEventListener("success", () => {
        const existing: unknown = request.result;
        if (isSigningKey(existing)) {
          finish(existing);
          return;
        }
        store.put(candidate, userId);
        finish(candidate);
      });
    });
  }

  hostKey(userId: string, machineId: string): Promise<string | null> {
    return transact(HOSTS, "readonly", (store, finish) => {
      const request = store.get([userId, machineId]);
      request.addEventListener("success", () => {
        const pinned: unknown = request.result;
        finish(is(PublicKey, pinned) ? pinned : null);
      });
    });
  }

  pinHostKey(userId: string, machineId: string, hostKey: string): Promise<void> {
    return transact(HOSTS, "readwrite", (store, finish) => {
      store.put(hostKey, [userId, machineId]);
      finish();
    });
  }

  unpinHostKey(userId: string, machineId: string): Promise<void> {
    return transact(HOSTS, "readwrite", (store, finish) => {
      store.delete([userId, machineId]);
      finish();
    });
  }
}
