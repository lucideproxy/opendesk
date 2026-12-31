import type { MiddlewareHandler } from "hono";
import { BRANDING_PATH } from "./routes/branding.ts";

const COMMON = {
  "x-content-type-options": "nosniff",
  "x-frame-options": "DENY",
  "cross-origin-opener-policy": "same-origin",
  "cross-origin-resource-policy": "same-origin",
};
const HSTS = { "strict-transport-security": "max-age=31536000" };

function transportHeaders(publicOrigin: string): Record<string, string> {
  return publicOrigin.startsWith("https:") ? HSTS : {};
}

function dashboardPolicy(publicOrigin: string): string {
  const socketOrigin = publicOrigin.replace(/^http/, "ws");
  return [
    "default-src 'none'",
    "script-src 'self'",
    "style-src 'self'",
    "img-src 'self' data: blob:",
    "font-src 'self'",
    "media-src 'self' blob:",
    "manifest-src 'self'",
    `connect-src 'self' ${socketOrigin}`,
    "base-uri 'none'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ].join("; ");
}

function apiHeaders(publicOrigin: string): Record<string, string> {
  return {
    ...COMMON,
    ...transportHeaders(publicOrigin),
    "cache-control": "no-store",
    "content-security-policy": "default-src 'none'; frame-ancestors 'none'",
    "referrer-policy": "no-referrer",
  };
}

function brandAssetHeaders(publicOrigin: string): Record<string, string> {
  return {
    ...COMMON,
    ...transportHeaders(publicOrigin),
    "content-security-policy":
      "default-src 'none'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'none'; sandbox",
    "referrer-policy": "no-referrer",
  };
}

function dashboardHeaders(publicOrigin: string): Record<string, string> {
  return {
    ...COMMON,
    ...transportHeaders(publicOrigin),
    "content-security-policy": dashboardPolicy(publicOrigin),
    "referrer-policy": "same-origin",
    "permissions-policy": "camera=(), geolocation=(), microphone=(), payment=(), usb=()",
  };
}

export function securityHeaders(publicOrigin: string): MiddlewareHandler {
  const api = apiHeaders(publicOrigin);
  const brandAsset = brandAssetHeaders(publicOrigin);
  const dashboard = dashboardHeaders(publicOrigin);
  const headersFor = (path: string) => {
    if (path.startsWith("/api/")) return api;
    return path.startsWith(`${BRANDING_PATH}/`) ? brandAsset : dashboard;
  };
  return async (context, next) => {
    await next();
    if (context.res.status === 101) return;
    for (const [name, value] of Object.entries(headersFor(context.req.path)))
      context.header(name, value);
  };
}
