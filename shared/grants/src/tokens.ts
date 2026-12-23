import { Id, MachineName, PublicKey } from "@dididesk/protocol";
import { decodeJwt, decodeProtectedHeader, jwtVerify, SignJWT } from "jose";
import * as v from "valibot";
import { randomId } from "./encoding.ts";
import { importPublicKey, type SigningKey } from "./keys.ts";

export const MAX_TOKEN_SECONDS = 300;
export const CLOCK_TOLERANCE_SECONDS = 60;

const Subject = v.pipe(v.string(), v.minLength(1), v.maxLength(256));
const Origin = v.pipe(v.string(), v.url());
const base = { v: v.literal(1), iss: PublicKey, iat: v.number(), exp: v.number(), jti: Id };

export const Permission = v.picklist(["view", "control"]);
export type Permission = v.InferOutput<typeof Permission>;

export const GrantClaims = v.object({
  ...base,
  sub: Subject,
  aud: Id,
  vk: PublicKey,
  perm: v.pipe(v.array(Permission), v.minLength(1), v.includes("view")),
});
export const EnrollmentClaims = v.object({ ...base, aud: Id, dk: PublicKey, label: MachineName });
export const HostClaims = v.object({ ...base, aud: Origin, mid: Id });
export const ProjectClaims = v.object({ ...base, aud: Origin, sub: Subject });
export const KeyClaims = v.object({ ...base, aud: Origin });

export type GrantClaims = v.InferOutput<typeof GrantClaims>;
export type EnrollmentClaims = v.InferOutput<typeof EnrollmentClaims>;
export type HostClaims = v.InferOutput<typeof HostClaims>;
export type ProjectClaims = v.InferOutput<typeof ProjectClaims>;
export type KeyClaims = v.InferOutput<typeof KeyClaims>;

type TokenKind = "grant" | "enroll" | "host" | "project" | "key";
type Issued = "v" | "iss" | "iat" | "exp" | "jti";
export type TokenTiming = { now?: Date; ttlSeconds?: number; id?: string };
export type VerifyTiming = { now?: Date };

function tokenType(kind: TokenKind): string {
  return `dididesk-${kind}+jwt`;
}

function sign(
  kind: TokenKind,
  key: SigningKey,
  claims: Record<string, unknown>,
  timing: TokenTiming = {},
): Promise<string> {
  const issuedAt = Math.floor((timing.now ?? new Date()).getTime() / 1000);
  const lifetime = timing.ttlSeconds ?? 120;
  if (lifetime <= 0 || lifetime > MAX_TOKEN_SECONDS) {
    throw new RangeError(`token lifetime must be 1 to ${MAX_TOKEN_SECONDS} seconds`);
  }
  return new SignJWT({ v: 1, ...claims })
    .setProtectedHeader({ alg: "EdDSA", typ: tokenType(kind) })
    .setIssuer(key.publicKey)
    .setIssuedAt(issuedAt)
    .setExpirationTime(issuedAt + lifetime)
    .setJti(timing.id ?? randomId())
    .sign(key.privateKey);
}

async function verify<const S extends v.GenericSchema>(
  kind: TokenKind,
  schema: S,
  token: string,
  issuerKey: string,
  audience: string,
  timing: VerifyTiming = {},
): Promise<v.InferOutput<S> | null> {
  try {
    const { payload } = await jwtVerify(token, await importPublicKey(issuerKey), {
      algorithms: ["EdDSA"],
      typ: tokenType(kind),
      issuer: issuerKey,
      audience,
      clockTolerance: CLOCK_TOLERANCE_SECONDS,
      currentDate: timing.now ?? new Date(),
      requiredClaims: ["iat", "exp", "jti"],
    });
    const issuedAt = payload.iat ?? 0;
    const expiresAt = payload.exp ?? 0;
    const now = (timing.now ?? new Date()).getTime() / 1000;
    if (expiresAt <= issuedAt || expiresAt - issuedAt > MAX_TOKEN_SECONDS) return null;
    if (issuedAt > now + CLOCK_TOLERANCE_SECONDS) return null;
    const result = v.safeParse(schema, payload);
    return result.success ? result.output : null;
  } catch {
    return null;
  }
}

export function readIssuer(token: string): string | null {
  try {
    if (decodeProtectedHeader(token).alg !== "EdDSA") return null;
    const { iss } = decodeJwt(token);
    return v.is(PublicKey, iss) ? iss : null;
  } catch {
    return null;
  }
}

export function signGrant(
  key: SigningKey,
  claims: Omit<GrantClaims, Issued>,
  timing?: TokenTiming,
): Promise<string> {
  return sign("grant", key, claims, timing);
}

export function verifyGrant(
  token: string,
  issuerKey: string,
  machineId: string,
  timing?: VerifyTiming,
): Promise<GrantClaims | null> {
  return verify("grant", GrantClaims, token, issuerKey, machineId, timing);
}

export function signEnrollment(
  key: SigningKey,
  claims: Omit<EnrollmentClaims, Issued>,
  timing?: TokenTiming,
): Promise<string> {
  return sign("enroll", key, claims, timing);
}

export function verifyEnrollment(
  token: string,
  recoveryKey: string,
  machineId: string,
  timing?: VerifyTiming,
): Promise<EnrollmentClaims | null> {
  return verify("enroll", EnrollmentClaims, token, recoveryKey, machineId, timing);
}

export function signHostToken(
  key: SigningKey,
  claims: Omit<HostClaims, Issued>,
  timing?: TokenTiming,
): Promise<string> {
  return sign("host", key, claims, timing);
}

export function verifyHostToken(
  token: string,
  hostKey: string,
  origin: string,
  timing?: VerifyTiming,
): Promise<HostClaims | null> {
  return verify("host", HostClaims, token, hostKey, origin, timing);
}

export function signProjectToken(
  key: SigningKey,
  claims: Omit<ProjectClaims, Issued>,
  timing?: TokenTiming,
): Promise<string> {
  return sign("project", key, claims, timing);
}

export function verifyProjectToken(
  token: string,
  projectKey: string,
  origin: string,
  timing?: VerifyTiming,
): Promise<ProjectClaims | null> {
  return verify("project", ProjectClaims, token, projectKey, origin, timing);
}

export function signKeyProof(
  key: SigningKey,
  origin: string,
  timing?: TokenTiming,
): Promise<string> {
  return sign("key", key, { aud: origin }, timing);
}

export async function verifyKeyProof(
  token: string,
  origin: string,
  timing?: VerifyTiming,
): Promise<string | null> {
  const key = readIssuer(token);
  if (!key) return null;
  return (await verify("key", KeyClaims, token, key, origin, timing)) ? key : null;
}
