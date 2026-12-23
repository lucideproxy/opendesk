import { fingerprint, signKeyProof, toBase64Url } from "@dididesk/client/server";
import * as v from "valibot";
import { loadProjectKey, Origin } from "../src/config.ts";

const PROOF_SECONDS = 300;

const server = v.safeParse(Origin, process.env["DIDIDESK_URL"]);
if (!server.success) {
  throw new Error("set DIDIDESK_URL to the address of your Dididesk server first");
}

const existing = process.env["DIDIDESK_PROJECT_KEY"];
const seed = existing || toBase64Url(crypto.getRandomValues(new Uint8Array(32)));
const key = await loadProjectKey(seed);

if (!existing) console.log(`DIDIDESK_PROJECT_KEY=${seed}`);
console.error(`Fingerprint, shown on each computer you pair: ${await fingerprint(key.publicKey)}`);
console.error(`Proof to paste into the dashboard at ${server.output} within 5 minutes:`);
console.error(await signKeyProof(key, server.output, { ttlSeconds: PROOF_SECONDS }));
