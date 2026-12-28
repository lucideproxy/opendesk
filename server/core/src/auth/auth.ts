import { MIN_PASSWORD_LENGTH } from "@opendesk/protocol";
import { betterAuth } from "better-auth";
import { drizzleAdapter } from "better-auth/adapters/drizzle";
import { APIError, createAuthMiddleware, isAPIError } from "better-auth/api";
import { eq } from "drizzle-orm";
import type { Configuration } from "../configuration.ts";
import type { Database } from "../database/database.ts";
import * as schema from "../database/schema.ts";
import type { Mailer } from "../mail/mailer.ts";
import type { SignalingHub } from "../signaling/hub.ts";
import { describeError, type Log, withoutQueryParameters } from "../support/log.ts";
import { CONFIRMATION_LIFETIME_MINUTES, createAccountMail } from "./account-mail.ts";
import { removeAccessOfSession } from "./browser-access.ts";
import { RESET_LIFETIME_MINUTES } from "./password-reset.ts";
import type { PasswordHasher } from "./passwords.ts";
import { FIRST_ACCOUNT_ID, isSignupOpen } from "./signup.ts";

export const AUTH_PATH = "/api/auth";

const MAIL_PATHS = ["/request-password-reset", "/send-verification-email"];

export type AuthDependencies = {
  configuration: Configuration;
  database: Database;
  hub: SignalingHub;
  passwords: PasswordHasher;
  mailer: Mailer | null;
  log: Log;
};
export type SignedInUser = { userId: string; sessionId: string; renewedCookies: string[] };
export type Auth = {
  handle(request: Request): Promise<Response>;
  confirmEmail(token: string, headers: Headers): Promise<Response>;
  signedInUser(headers: Headers): Promise<SignedInUser | null>;
};

export function createAuth(dependencies: AuthDependencies): Auth {
  const { configuration, database, passwords, mailer, log } = dependencies;
  const mail = mailer && createAccountMail(mailer, configuration);
  const auth = betterAuth({
    appName: configuration.name,
    baseURL: configuration.publicOrigin,
    basePath: AUTH_PATH,
    secret: configuration.authSecret,
    trustedOrigins: [configuration.publicOrigin],
    database: drizzleAdapter(database, { provider: "sqlite", schema }),
    emailAndPassword: {
      enabled: true,
      password: passwords,
      minPasswordLength: MIN_PASSWORD_LENGTH,
      requireEmailVerification: mail !== null,
      revokeSessionsOnPasswordReset: true,
      resetPasswordTokenExpiresIn: RESET_LIFETIME_MINUTES * 60,
      ...(mail && { sendResetPassword: mail.sendPasswordReset }),
      async onPasswordReset({ user }) {
        await database
          .update(schema.user)
          .set({ emailVerified: true })
          .where(eq(schema.user.id, user.id));
      },
    },
    emailVerification: {
      autoSignInAfterVerification: true,
      sendOnSignIn: false,
      expiresIn: CONFIRMATION_LIFETIME_MINUTES * 60,
      ...(mail && { sendVerificationEmail: mail.sendConfirmation }),
    },
    verification: { storeIdentifier: "hashed" },
    disabledPaths: mail ? [] : MAIL_PATHS,
    hooks: {
      before: createAuthMiddleware(async ({ path }) => {
        if (!path.startsWith("/sign-up")) return;
        if (await isSignupOpen(database, configuration.signup)) return;
        throw new APIError("FORBIDDEN", { message: "sign-up is closed" });
      }),
    },
    databaseHooks: {
      user: {
        create: {
          before: (user) =>
            Promise.resolve({
              data: configuration.signup === "first" ? { ...user, id: FIRST_ACCOUNT_ID } : user,
            }),
        },
      },
      session: {
        delete: {
          after: async (session) => {
            await removeAccessOfSession(dependencies, session).catch((error: unknown) => {
              const message = "removing a signed-out browser's access failed";
              log({ level: "error", message, error: describeError(error) });
            });
          },
        },
      },
    },
    rateLimit: { enabled: false },
    telemetry: { enabled: false },
    advanced: {
      useSecureCookies: configuration.publicOrigin.startsWith("https:"),
      defaultCookieAttributes: { sameSite: "strict", httpOnly: true },
      ipAddress: { disableIpTracking: true },
    },
    onAPIError: {
      onError: (error) => {
        if (isAPIError(error) && error.statusCode < 500) return;
        log({ level: "error", message: "auth", error: describeError(error) });
      },
    },
    logger: {
      level: "error",
      log: (_level, message) =>
        log({ level: "error", message: "auth", error: withoutQueryParameters(message) }),
    },
  });
  return {
    handle: (request) => auth.handler(request),
    confirmEmail(token, headers) {
      const url = new URL(`${AUTH_PATH}/verify-email`, configuration.publicOrigin);
      url.searchParams.set("token", token);
      return auth.handler(new Request(url, { headers }));
    },
    async signedInUser(headers) {
      const { response: found, headers: answered } = await auth.api.getSession({
        headers,
        returnHeaders: true,
      });
      return (
        found && {
          userId: found.user.id,
          sessionId: found.session.id,
          renewedCookies: answered.getSetCookie(),
        }
      );
    },
  };
}
