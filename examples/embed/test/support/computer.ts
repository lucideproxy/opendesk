import {
  generateSigningKey,
  proveHost,
  randomId,
  signHostToken,
  verifyClaimProof,
} from "@dididesk/grants";
import * as v from "valibot";

const CROCKFORD = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";

const CreatedPairing = v.object({ pairingId: v.string(), pollToken: v.string() });
const ClaimedPairing = v.object({
  status: v.literal("claimed"),
  machineId: v.string(),
  issuerKey: v.string(),
  issuerKind: v.picklist(["device", "project"]),
  claimProof: v.string(),
});

function randomCharacters(length: number): string {
  const bytes = crypto.getRandomValues(new Uint8Array(length));
  return Array.from(bytes, (byte) => CROCKFORD.charAt(byte % CROCKFORD.length)).join("");
}

export function formatCode(lookup: string, secret: string): string {
  return `${lookup}${secret}`.replace(/.{5}(?=.)/g, "$&-");
}

export async function announceComputer(origin: string, name: string) {
  const key = await generateSigningKey();
  const machineId = randomId();
  const code = { lookup: randomCharacters(5), secret: randomCharacters(15) };
  const identity = { machineId, hostKey: key.publicKey, name, platform: "macos" as const };
  const token = () => signHostToken(key, { aud: origin, mid: machineId });
  const created = await fetch(`${origin}/api/pairings`, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      authorization: `Bearer ${await token()}`,
    },
    body: JSON.stringify({
      ...identity,
      lookup: code.lookup,
      hostProof: await proveHost(code, identity),
    }),
  });
  const { pairingId, pollToken } = v.parse(CreatedPairing, await created.json());

  return {
    machineId,
    hostKey: key.publicKey,
    code: formatCode(code.lookup, code.secret),
    lookup: code.lookup,
    async pinnedIssuer(): Promise<{ key: string; kind: string } | null> {
      const response = await fetch(`${origin}/api/pairings/${pairingId}`, {
        headers: { authorization: `Bearer ${pollToken}` },
      });
      const status = v.safeParse(ClaimedPairing, await response.json());
      if (!status.success) return null;
      const { issuerKey, issuerKind, claimProof } = status.output;
      const claim = { machineId, hostKey: key.publicKey, issuerKey, issuerKind };
      const proven = await verifyClaimProof(code, claim, claimProof);
      return proven ? { key: issuerKey, kind: issuerKind } : null;
    },
    token,
  };
}
