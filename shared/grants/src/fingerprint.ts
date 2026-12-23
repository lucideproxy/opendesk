import { BASE32_ALPHABET } from "@dididesk/protocol";
import { fromBase64Url } from "./encoding.ts";

const FINGERPRINT_LENGTH = 12;

export async function fingerprint(publicKey: string): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", fromBase64Url(publicKey));
  const bits = new DataView(digest).getBigUint64(0) >> 4n;
  const code = Array.from({ length: FINGERPRINT_LENGTH }, (_, index) =>
    BASE32_ALPHABET.charAt(Number((bits >> BigInt(5 * (FINGERPRINT_LENGTH - 1 - index))) & 31n)),
  ).join("");
  return [code.slice(0, 4), code.slice(4, 8), code.slice(8)].join("-");
}
