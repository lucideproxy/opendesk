import { Token } from "@opendesk/protocol";
import { Hono } from "hono";
import * as v from "valibot";
import type { Auth } from "../../auth/auth.ts";
import type { SecurityEvents } from "../../support/security-events.ts";
import { recordAuthEvents } from "../auth-events.ts";
import { requireSameOrigin } from "../authentication.ts";
import { readBody } from "../body.ts";
import type { AppDependencies } from "../dependencies.ts";
import type { AppEnvironment } from "../environment.ts";
import { limitByAddress } from "../rate-limit.ts";
import { limitByEmail } from "../email-limit.ts";

const PASSWORD_PATHS = ["/sign-in/email", "/sign-up/email", "/change-password", "/reset-password"];
const MAIL_PATHS = ["/request-password-reset", "/send-verification-email"];
const ConfirmEmailRequest = v.object({ token: Token });

export function authRoutes(dependencies: AppDependencies, auth: Auth, events: SecurityEvents) {
  const { configuration, limiter } = dependencies;
  const routes = new Hono<AppEnvironment>();
  routes.use(requireSameOrigin(configuration.publicOrigin));
  routes.post("/sign-in/email", recordAuthEvents(dependencies, events, "auth.sign-in"));
  routes.post("/sign-up/email", recordAuthEvents(dependencies, events, "auth.sign-up"));
  for (const path of PASSWORD_PATHS) routes.use(path, limitByAddress(limiter, "sign-in"));
  routes.use("/sign-in/email", limitByEmail(limiter, "sign-in-email"));
  for (const path of MAIL_PATHS) {
    routes.use(path, limitByAddress(limiter, "sign-in"), limitByEmail(limiter, "mail"));
  }
  routes.get("/get-session", (context) => auth.handle(context.req.raw));
  for (const path of [...PASSWORD_PATHS, ...MAIL_PATHS, "/sign-out"]) {
    routes.post(path, (context) => auth.handle(context.req.raw));
  }
  routes.post("/verify-email", async (context) => {
    const { token } = await readBody(context, ConfirmEmailRequest);
    return auth.confirmEmail(token, context.req.raw.headers);
  });
  return routes;
}
