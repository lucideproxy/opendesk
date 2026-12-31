import { readIssuer, verifyHostToken, verifyKeyProof, verifyProjectToken } from "@opendesk/grants";
import { Token } from "@opendesk/protocol";
import type { Context, MiddlewareHandler } from "hono";
import * as v from "valibot";
import type { Auth, SignedInUser } from "../auth/auth.ts";
import type { Actor } from "../store/actor.ts";
import { isProject } from "../store/projects.ts";
import type { AppDependencies } from "./dependencies.ts";
import type { ActorEnvironment, UserEnvironment } from "./environment.ts";
import { ApiFailure } from "./failure.ts";

export const EXPECTED_USER_HEADER = "x-opendesk-expected-user";

const SAFE_METHODS = new Set(["GET", "HEAD", "OPTIONS"]);

const accountChanged = () =>
  new ApiFailure("unauthorized", "The signed-in account changed. Reload and try again.");

export function requireExpectedUser(
  expected: string | undefined,
  actual: string | undefined,
): void {
  if (expected !== undefined && expected !== actual) throw accountChanged();
}

export function refuseOtherUser(context: Context, user: SignedInUser): Response | null {
  const expected = context.req.header(EXPECTED_USER_HEADER);
  if (expected === undefined || expected === user.userId) return null;
  return accountChanged().toResponse(
    user.renewedCookies.map((cookie): [string, string] => ["set-cookie", cookie]),
  );
}

export function readBearer(context: Context): string | null {
  return /^Bearer ([^\s]+)$/i.exec(context.req.header("authorization") ?? "")?.[1] ?? null;
}

export async function requireHostToken(
  context: Context,
  { clock, configuration }: AppDependencies,
  { machineId, hostKey }: { machineId: string; hostKey: string },
): Promise<void> {
  const token = readBearer(context);
  const timing = { now: clock.now() };
  const claims = v.is(Token, token)
    ? await verifyHostToken(token, hostKey, configuration.publicOrigin, timing)
    : null;
  if (claims?.mid !== machineId) throw new ApiFailure("unauthorized", "invalid host token");
}

export async function requireKeyProof(
  { clock, configuration }: AppDependencies,
  proof: string,
): Promise<string> {
  const key = await verifyKeyProof(proof, configuration.publicOrigin, { now: clock.now() });
  if (!key) throw new ApiFailure("bad-request", "invalid or expired key proof");
  return key;
}

export function requireSameOrigin(publicOrigin: string): MiddlewareHandler {
  return async (context, next) => {
    checkOrigin(context, publicOrigin);
    await next();
  };
}

function checkOrigin(context: Context, publicOrigin: string): void {
  if (SAFE_METHODS.has(context.req.method)) return;
  if (context.req.header("origin") !== publicOrigin) {
    throw new ApiFailure("forbidden", "the request came from another origin");
  }
}

async function authenticateUser(
  context: Context,
  auth: Auth,
  publicOrigin: string,
): Promise<SignedInUser> {
  checkOrigin(context, publicOrigin);
  const user = await auth.signedInUser(context.req.raw.headers);
  if (!user) throw new ApiFailure("unauthorized", "sign in first");
  return user;
}

function keepSignedIn(context: Context, { renewedCookies }: SignedInUser): void {
  for (const cookie of renewedCookies) context.header("set-cookie", cookie, { append: true });
}

async function authenticateProject(
  { database, clock, configuration }: AppDependencies,
  token: string,
): Promise<Actor> {
  const projectKey = v.is(Token, token) ? readIssuer(token) : null;
  const claims =
    projectKey && (await isProject(database, projectKey))
      ? await verifyProjectToken(token, projectKey, configuration.publicOrigin, {
          now: clock.now(),
        })
      : null;
  if (!projectKey || !claims) throw new ApiFailure("unauthorized", "invalid project token");
  return { kind: "project", projectKey, projectUser: claims.sub };
}

export function requireActor(
  dependencies: AppDependencies,
  auth: Auth,
): MiddlewareHandler<ActorEnvironment> {
  const { publicOrigin } = dependencies.configuration;
  return async (context, next) => {
    const token = readBearer(context);
    if (token) {
      const actor = await authenticateProject(dependencies, token);
      requireExpectedUser(context.req.header(EXPECTED_USER_HEADER), undefined);
      context.set("actor", actor);
      await next();
      return;
    }
    const user = await authenticateUser(context, auth, publicOrigin);
    const refusal = refuseOtherUser(context, user);
    if (refusal) return refusal;
    context.set("actor", { kind: "user", userId: user.userId });
    await next();
    keepSignedIn(context, user);
  };
}

export function requireUser(
  dependencies: AppDependencies,
  auth: Auth,
): MiddlewareHandler<UserEnvironment> {
  const { publicOrigin } = dependencies.configuration;
  return async (context, next) => {
    const user = await authenticateUser(context, auth, publicOrigin);
    const refusal = refuseOtherUser(context, user);
    if (refusal) return refusal;
    context.set("userId", user.userId);
    context.set("sessionId", user.sessionId);
    await next();
    keepSignedIn(context, user);
  };
}
