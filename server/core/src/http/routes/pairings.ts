import { randomId } from "@opendesk/grants";
import {
  type ClaimPairingRequest,
  ComputerApproval,
  CreatePairingRequest,
  type CreatePairingResponse,
  LookupPairingRequest,
  type LookupPairingResponse,
  type PairingStatus,
} from "@opendesk/protocol";
import { Hono } from "hono";
import type { Auth } from "../../auth/auth.ts";
import type { Database } from "../../database/database.ts";
import { PAIRING_LIFETIME_MS } from "../../pairing-lifetime.ts";
import type { Actor } from "../../store/actor.ts";
import { findSignedInBrowser } from "../../store/devices.ts";
import { claimMachine, findMachine } from "../../store/machines.ts";
import { findOpenPairing, findPairing, insertPairing } from "../../store/pairings.ts";
import { matchesDigest, randomBase64Url, sha256 } from "../../support/secrets.ts";
import {
  readBearer,
  requireActor,
  requireExpectedUser,
  requireHostToken,
} from "../authentication.ts";
import { readBody } from "../body.ts";
import type { AppDependencies } from "../dependencies.ts";
import type { ActorEnvironment } from "../environment.ts";
import { ApiFailure } from "../failure.ts";
import { limitByActor, limitByAddress } from "../rate-limit.ts";

const POLL_TOKEN_BYTES = 32;

async function checkIssuer(
  database: Database,
  actor: Actor,
  { issuerKey, issuerKind }: ClaimPairingRequest,
  now: Date,
): Promise<void> {
  const allowed =
    actor.kind === "project"
      ? issuerKind === "project" && issuerKey === actor.projectKey
      : issuerKind === "device" &&
        (await findSignedInBrowser(database, { userId: actor.userId, key: issuerKey }, now));
  if (!allowed) throw new ApiFailure("forbidden", "the issuer key does not belong to the caller");
}

async function explainFailedClaim(database: Database, id: string, now: number) {
  const found = await findPairing(database, id);
  if (!found) return new ApiFailure("not-found", "no such pairing");
  if (found.claim) return new ApiFailure("conflict", "this pairing was already claimed");
  if (found.pairing.expiresAt <= now) return new ApiFailure("expired", "this pairing has expired");
  return new ApiFailure("conflict", "this machine is already registered");
}

export function pairingRoutes(dependencies: AppDependencies, auth: Auth) {
  const { database, limiter, clock } = dependencies;
  const authenticated = requireActor(dependencies, auth);
  const routes = new Hono<ActorEnvironment>();

  routes.post("/", limitByAddress(limiter, "pairing-create"), async (context) => {
    const request = await readBody(context, CreatePairingRequest);
    await requireHostToken(context, dependencies, request);
    if (await findMachine(database, request.machineId)) {
      throw new ApiFailure("conflict", "this machine is already registered");
    }
    const now = clock.now().getTime();
    const pollToken = randomBase64Url(POLL_TOKEN_BYTES);
    const response: CreatePairingResponse = {
      pairingId: randomId(),
      pollToken,
      expiresAt: now + PAIRING_LIFETIME_MS,
    };
    const pairing = {
      ...request,
      id: response.pairingId,
      pollTokenHash: await sha256(pollToken),
      expiresAt: response.expiresAt,
    };
    if (!(await insertPairing(database, pairing, now))) {
      throw new ApiFailure("conflict", "this code is in use, pick another");
    }
    return context.json(response, 201);
  });

  routes.post(
    "/lookup",
    authenticated,
    limitByActor(limiter, "pairing-lookup"),
    async (context) => {
      const { lookup, expectedUserId } = await readBody(context, LookupPairingRequest);
      const actor = context.get("actor");
      const userId = actor.kind === "user" ? actor.userId : undefined;
      requireExpectedUser(expectedUserId, userId);
      const pairing = await findOpenPairing(database, lookup, clock.now().getTime());
      if (!pairing) throw new ApiFailure("not-found", "no computer is waiting with this code");
      const { id: pairingId, machineId, hostKey, name, platform, hostProof } = pairing;
      const response: LookupPairingResponse = {
        ...(expectedUserId && { userId }),
        pairingId,
        machineId,
        hostKey,
        name,
        platform,
        hostProof,
      };
      return context.json(response);
    },
  );

  routes.post("/:id/claim", authenticated, async (context) => {
    const actor = context.get("actor");
    const pairingId = context.req.param("id");
    const approval = await readBody(context, ComputerApproval);
    requireExpectedUser(approval.expectedUserId, actor.kind === "user" ? actor.userId : undefined);
    const request = "claim" in approval ? approval.claim : approval;
    await checkIssuer(database, actor, request, clock.now());
    const now = clock.now().getTime();
    const machineId = await claimMachine(database, { pairingId, actor, request, now });
    if (!machineId) throw await explainFailedClaim(database, pairingId, now);
    return context.json({ machineId });
  });

  routes.get("/:id", async (context) => {
    const token = readBearer(context);
    if (!token) throw new ApiFailure("unauthorized", "a poll token is required");
    const found = await findPairing(database, context.req.param("id"));
    if (!found) throw new ApiFailure("not-found", "no such pairing");
    const { pairing, claim } = found;
    if (!(await matchesDigest(token, pairing.pollTokenHash))) {
      throw new ApiFailure("unauthorized", "invalid poll token");
    }
    if (!claim && pairing.expiresAt <= clock.now().getTime()) {
      throw new ApiFailure("expired", "this pairing has expired");
    }
    const status: PairingStatus = claim
      ? { status: "claimed", machineId: pairing.machineId, ...claim }
      : { status: "pending", expiresAt: pairing.expiresAt };
    return context.json(status);
  });

  return routes;
}
