import type { MiddlewareHandler } from "hono";

export function contentSecurityPolicy(didiDeskOrigin: string): string {
  const signalingOrigin = didiDeskOrigin.replace(/^http/, "ws");
  return [
    "default-src 'none'",
    "script-src 'self'",
    "style-src 'self'",
    "img-src 'self' data:",
    `connect-src 'self' ${signalingOrigin}`,
    "base-uri 'none'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ].join("; ");
}

export function securityHeaders(didiDeskOrigin: string): MiddlewareHandler {
  const headers = {
    "content-security-policy": contentSecurityPolicy(didiDeskOrigin),
    "x-content-type-options": "nosniff",
    "referrer-policy": "same-origin",
    "cache-control": "no-store",
  };
  return async (context, next) => {
    await next();
    for (const [name, value] of Object.entries(headers)) context.header(name, value);
  };
}
