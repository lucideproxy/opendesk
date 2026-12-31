export {
  fingerprint,
  fromBase64Url,
  type Permission,
  signGrant,
  type SigningKey,
  signingKeyFromSeed,
  signKeyProof,
  signProjectToken,
  toBase64Url,
} from "@opendesk/grants";
export * from "../pairing/index.ts";
export {
  prepareProjectPairing,
  type ProjectIssuer,
  type ProjectPairing,
} from "../pairing/claim-pairing.ts";
