import { Hono } from "hono";
import { deleteCookie, getCookie, setCookie } from "hono/cookie";
import { checkPassword } from "../accounts.ts";
import type { Config } from "../config.ts";
import type { AppEnvironment } from "../http/environment.ts";
import { readBody, requireUser, SESSION_COOKIE } from "../http/guards.ts";
import { SESSION_SECONDS, type Sessions } from "../sessions.ts";
import { type Account, Credentials } from "../shared/api.ts";

export function sessionRoutes(config: Config, sessions: Sessions) {
  const routes = new Hono<AppEnvironment>();
  const secure = config.appOrigin.startsWith("https:");

  routes.post("/login", async (context) => {
    const credentials = await readBody(context, Credentials);
    const user = credentials && checkPassword(credentials.name, credentials.password);
    if (!user) return context.json({ error: "Wrong name or password" }, 401);
    setCookie(context, SESSION_COOKIE, sessions.start(user.id), {
      httpOnly: true,
      sameSite: "Strict",
      secure,
      path: "/",
      maxAge: SESSION_SECONDS,
    });
    return context.body(null, 204);
  });

  routes.post("/logout", (context) => {
    sessions.end(getCookie(context, SESSION_COOKIE) ?? "");
    deleteCookie(context, SESSION_COOKIE, { path: "/", secure });
    return context.body(null, 204);
  });

  routes.get("/me", requireUser(sessions), (context) => {
    const { id, plan } = context.get("user");
    const account: Account = { name: id, plan, didiDeskUrl: config.didiDeskOrigin };
    return context.json(account);
  });

  return routes;
}
