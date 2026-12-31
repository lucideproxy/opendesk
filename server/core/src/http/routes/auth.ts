import { Token } from "@opendesk/protocol";
import { Hono, type MiddlewareHandler } from "hono";
import * as v from "valibot";
import type { Auth } from "../../auth/auth.ts";
import type { SecurityEvents } from "../../support/security-events.ts";
import { recordAuthEvents } from "../auth-events.ts";
import { EXPECTED_USER_HEADER, refuseOtherUser, requireSameOrigin } from "../authentication.ts";
import { readBody } from "../body.ts";
import type { AppDependencies } from "../dependencies.ts";
import type { AppEnvironment } from "../environment.ts";
import { protectionKey } from "../relay-protection.ts";
import { limitByAddress, refuseAbove } from "../rate-limit.ts";
import { limitByEmail } from "../email-limit.ts";

const PASSWORD_PATHS = ["/sign-in/email", "/sign-up/email", "/change-password", "/reset-password"];
const MAIL_PATHS = ["/request-password-reset", "/send-verification-email"];
const ConfirmEmailRequest = v.object({ token: Token });

function keepOtherUserSignedIn(auth: Auth): MiddlewareHandler<AppEnvironment> {
  return async (context, next) => {
    if (context.req.header(EXPECTED_USER_HEADER) !== undefined) {
      const user = await auth.signedInUser(context.req.raw.headers);
      const refusal = user && refuseOtherUser(context, user);
      if (refusal) return refusal;
    }
    await next();
  };
}

function limitSignups(dependencies: AppDependencies): MiddlewareHandler<AppEnvironment> {
  return async (context, next) => {
    const value = context.req.header("x-opendesk-signup-check");
    if (dependencies.relayProtection && value && /^[0-9a-f]{64}$/.test(value)) {
      const key = await protectionKey(dependencies.configuration.authSecret, "signup", value);
      const refusal = await refuseAbove(dependencies.limiter, "mail", `signup:${key}`);
      if (refusal) return refusal;
    }
    await next();
  };
}

function challengePassword(
  dependencies: AppDependencies,
  action: "login" | "signup",
): MiddlewareHandler<AppEnvironment> {
  return async (context, next) => {
    const challenge = dependencies.turnstile;
    if (challenge) {
      const req = context.req.raw;
      const token = req.headers.get("x-opendesk-turnstile");
      const allowed =
        challenge.origin === dependencies.configuration.publicOrigin &&
        new URL(req.url).origin === challenge.origin &&
        token &&
        (await challenge.verify(action, token, dependencies.clientAddress(req)));
      if (!allowed)
        return context.json(
          { code: "VERIFICATION_REQUIRED", message: "Verification failed. Please try again." },
          403,
        );
    }
    await next();
  };
}

export function authRoutes(dependencies: AppDependencies, auth: Auth, events: SecurityEvents) {
  const { configuration, limiter } = dependencies;
  const routes = new Hono<AppEnvironment>();
  routes.use(requireSameOrigin(configuration.publicOrigin));
  routes.post("/sign-in/email", recordAuthEvents(dependencies, events, "auth.sign-in"));
  routes.post("/sign-up/email", recordAuthEvents(dependencies, events, "auth.sign-up"));
  for (const path of PASSWORD_PATHS) routes.use(path, limitByAddress(limiter, "sign-in"));
  routes.post("/sign-in/email", challengePassword(dependencies, "login"));
  routes.post(
    "/sign-up/email",
    challengePassword(dependencies, "signup"),
    limitSignups(dependencies),
  );
  routes.use("/sign-in/email", limitByEmail(limiter, "sign-in-email"));
  for (const path of MAIL_PATHS) {
    routes.use(path, limitByAddress(limiter, "sign-in"), limitByEmail(limiter, "mail"));
  }
  routes.get("/get-session", (context) => auth.handle(context.req.raw));
  routes.use("/sign-out", keepOtherUserSignedIn(auth));
  routes.use("/change-password", keepOtherUserSignedIn(auth));
  for (const path of [...PASSWORD_PATHS, ...MAIL_PATHS, "/sign-out"]) {
    routes.post(path, (context) => auth.handle(context.req.raw));
  }
  routes.post("/verify-email", async (context) => {
    const { token } = await readBody(context, ConfirmEmailRequest);
    return auth.confirmEmail(token, context.req.raw.headers);
  });
  return routes;
}
