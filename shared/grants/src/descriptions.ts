import { utf8 } from "./encoding.ts";
import { type SigningKey, signText, verifyText } from "./keys.ts";

export type SignedDescription = {
  kind: "offer" | "answer";
  machineId: string;
  sessionId: string;
  attempt: number;
  challenge: string;
  sdp: string;
};

function descriptionBytes(description: SignedDescription): Uint8Array<ArrayBuffer> {
  return utf8(
    [
      "dididesk.sdp.v1",
      description.kind,
      description.machineId,
      description.sessionId,
      String(description.attempt),
      description.challenge,
      description.sdp,
    ].join("\n"),
  );
}

export function signDescription(key: SigningKey, description: SignedDescription): Promise<string> {
  return signText(key, descriptionBytes(description));
}

export function verifyDescription(
  publicKey: string,
  description: SignedDescription,
  signature: string,
): Promise<boolean> {
  return verifyText(publicKey, signature, descriptionBytes(description));
}
