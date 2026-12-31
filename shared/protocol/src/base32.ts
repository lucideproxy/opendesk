export const BASE32_ALPHABET = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";

export const PAIRING_LOOKUP_LENGTH = 5;
export const PAIRING_CODE_LENGTH = 20;

export type PairingCode = { lookup: string; secret: string };

export function normalizeCode(input: string): string {
  return input.toUpperCase().replace(/[\s-]/g, "").replace(/O/g, "0").replace(/[IL]/g, "1");
}

function isBase32(text: string): boolean {
  return Array.from(text).every((character) => BASE32_ALPHABET.includes(character));
}

export function groupCode(code: string): string {
  return code.match(/.{1,5}/g)?.join("-") ?? "";
}

export function randomPairingCode(): PairingCode {
  const bytes = crypto.getRandomValues(new Uint8Array(PAIRING_CODE_LENGTH));
  const code = Array.from(bytes, (byte) => BASE32_ALPHABET[byte & 31]).join("");
  return {
    lookup: code.slice(0, PAIRING_LOOKUP_LENGTH),
    secret: code.slice(PAIRING_LOOKUP_LENGTH),
  };
}

export function parseHostLogin(fragment: string): PairingCode | null {
  const match = /^#login=([0-9A-HJKMNP-TV-Z]{5})\.([A-Za-z0-9_-]{43})$/.exec(fragment);
  const lookup = match?.[1];
  const secret = match?.[2];
  return lookup && secret ? { lookup, secret } : null;
}

export function parsePairingCode(input: string): PairingCode | null {
  const code = normalizeCode(input);
  if (code.length !== PAIRING_CODE_LENGTH || !isBase32(code)) return null;
  return {
    lookup: code.slice(0, PAIRING_LOOKUP_LENGTH),
    secret: code.slice(PAIRING_LOOKUP_LENGTH),
  };
}
