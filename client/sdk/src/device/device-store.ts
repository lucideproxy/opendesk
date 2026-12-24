import type { SigningKey } from "@opendesk/grants";
import { PublicKey } from "@opendesk/protocol";
import { is } from "valibot";
import { OpenDeskError } from "../errors.ts";

const DATABASE = "opendesk";
const VERSION = 1;
const DEVICES = "devices";

function storageError(cause: unknown): OpenDeskError {
  return new OpenDeskError("storage-unavailable", "This browser cannot store device keys", {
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
    request.addEventListener("upgradeneeded", () => request.result.createObjectStore(DEVICES));
    request.addEventListener("success", () => {
      const database = request.result;
      database.addEventListener("versionchange", () => database.close());
      resolve(database);
    });
    request.addEventListener("error", () => reject(storageError(request.error)));
  });
}

async function openDeviceDatabase(): Promise<IDBDatabase> {
  try {
    return await openDatabase();
  } catch (error) {
    throw error instanceof OpenDeskError ? error : storageError(error);
  }
}

export async function loadOrSaveKey(userId: string, candidate: SigningKey): Promise<SigningKey> {
  const database = await openDeviceDatabase();
  try {
    return await new Promise<SigningKey>((resolve, reject) => {
      const transaction = database.transaction(DEVICES, "readwrite");
      const fail = () => reject(storageError(transaction.error));
      transaction.addEventListener("abort", fail);
      transaction.addEventListener("error", fail);
      const store = transaction.objectStore(DEVICES);
      const request = store.get(userId);
      request.addEventListener("success", () => {
        const existing: unknown = request.result;
        const key = isSigningKey(existing) ? existing : candidate;
        if (key === candidate) store.put(candidate, userId);
        transaction.addEventListener("complete", () => resolve(key));
      });
    });
  } finally {
    database.close();
  }
}
