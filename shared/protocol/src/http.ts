import * as v from "valibot";
import { FormFactor } from "./form-factor.ts";
import { Digest, Id, MachineName, Platform, PublicKey, Token } from "./ids.ts";
import { Route } from "./routes.ts";

export const MIN_PASSWORD_LENGTH = 10;

export const IssuerKind = v.picklist(["device", "project"]);
export type IssuerKind = v.InferOutput<typeof IssuerKind>;

const Lookup = v.pipe(v.string(), v.regex(/^[0-9A-HJKMNP-TV-Z]{5}$/));
const PollToken = v.pipe(v.string(), v.regex(/^[A-Za-z0-9_-]{43}$/));
const Label = MachineName;

export const HexColor = v.pipe(v.string(), v.regex(/^#[0-9a-f]{6}$/i));
export const Branding = v.object({
  accent: v.nullable(HexColor),
  logo: v.nullable(v.string()),
  helpUrl: v.nullable(v.string()),
  downloads: v.object({ mac: v.nullable(v.string()), windows: v.nullable(v.string()) }),
});
export const ServerConfig = v.object({
  name: v.string(),
  routes: v.array(Route),
  signup: v.boolean(),
  turnstileSiteKey: v.optional(v.string()),
  signInOrigin: v.optional(v.pipe(v.string(), v.url(), v.startsWith("https://"))),
  email: v.boolean(),
  branding: v.optional(Branding),
  securityEvents: v.optional(v.picklist(["hashed", "ip"])),
  relayMetered: v.optional(v.boolean()),
  relayProtection: v.optional(v.boolean()),
});

export const RelayAllowance = v.object({
  month: v.string(),
  day: v.optional(v.string()),
  resetsAt: v.optional(v.string()),
  reservedSeconds: v.number(),
  cloudflare: v.optional(
    v.nullable(
      v.object({
        ingressBytes: v.number(),
        egressBytes: v.number(),
        from: v.string(),
        to: v.string(),
      }),
    ),
  ),
  limitSeconds: v.nullable(v.number()),
});

export const CreatePairingRequest = v.object({
  machineId: Id,
  lookup: Lookup,
  hostKey: PublicKey,
  name: MachineName,
  platform: Platform,
  hostProof: Digest,
});
export const CreatePairingResponse = v.object({
  pairingId: Id,
  pollToken: PollToken,
  expiresAt: v.number(),
});

const UserId = v.pipe(v.string(), v.minLength(1), v.maxLength(256));
const ExpectedUser = v.optional(UserId);

export const LookupPairingRequest = v.object({ lookup: Lookup, expectedUserId: ExpectedUser });
export const LookupPairingResponse = v.object({
  userId: ExpectedUser,
  pairingId: Id,
  machineId: Id,
  hostKey: PublicKey,
  name: MachineName,
  platform: Platform,
  hostProof: Digest,
});

export const ClaimPairingRequest = v.object({
  expectedUserId: ExpectedUser,
  issuerKey: PublicKey,
  issuerKind: IssuerKind,
  claimProof: Digest,
});
export const ComputerApproval = v.union([
  v.object({ expectedUserId: UserId, claim: ClaimPairingRequest }),
  ClaimPairingRequest,
]);
export const ClaimPairingResponse = v.object({ machineId: Id });

export const PairingStatus = v.variant("status", [
  v.object({ status: v.literal("pending"), expiresAt: v.number() }),
  v.object({
    status: v.literal("claimed"),
    machineId: Id,
    issuerKey: PublicKey,
    issuerKind: IssuerKind,
    claimProof: Digest,
  }),
]);

export const Machine = v.object({
  id: Id,
  name: MachineName,
  platform: Platform,
  hostKey: PublicKey,
  online: v.boolean(),
  lastSeenAt: v.nullable(v.number()),
  formFactor: v.optional(FormFactor),
});
export const RenameMachineRequest = v.object({ name: MachineName });
export const ReplaceMachineRequest = v.object({
  expectedUserId: UserId,
  previous: v.object({
    id: Id,
    hostKey: PublicKey,
    name: MachineName,
    lastSeenAt: v.nullable(v.pipe(v.number(), v.safeInteger(), v.minValue(0))),
  }),
  hostKey: PublicKey,
});
export type ReplaceMachineRequest = v.InferOutput<typeof ReplaceMachineRequest>;

export const Device = v.object({ key: PublicKey, label: Label, createdAt: v.number() });
export const RegisterDeviceRequest = v.object({
  proof: Token,
  label: Label,
  expectedUserId: ExpectedUser,
});

export const BrowserRegistration = v.union([
  v.object({ expectedUserId: UserId, device: RegisterDeviceRequest }),
  RegisterDeviceRequest,
]);

export const Project = v.object({ key: PublicKey, name: Label, createdAt: v.number() });
export const RegisterProjectRequest = v.object({ proof: Token, name: Label });

export const ApiErrorCode = v.picklist([
  "bad-request",
  "unauthorized",
  "forbidden",
  "not-found",
  "conflict",
  "expired",
  "rate-limited",
  "internal",
]);
export const ApiError = v.object({
  error: v.object({ code: ApiErrorCode, message: v.string() }),
});

export type RelayAllowance = v.InferOutput<typeof RelayAllowance>;
export type Branding = v.InferOutput<typeof Branding>;
export type ServerConfig = v.InferOutput<typeof ServerConfig>;
export type CreatePairingRequest = v.InferOutput<typeof CreatePairingRequest>;
export type CreatePairingResponse = v.InferOutput<typeof CreatePairingResponse>;
export type LookupPairingResponse = v.InferOutput<typeof LookupPairingResponse>;
export type ClaimPairingRequest = v.InferOutput<typeof ClaimPairingRequest>;
export type PairingStatus = v.InferOutput<typeof PairingStatus>;
export type Machine = v.InferOutput<typeof Machine>;
export type Device = v.InferOutput<typeof Device>;
export type Project = v.InferOutput<typeof Project>;
export type ApiErrorCode = v.InferOutput<typeof ApiErrorCode>;
