import { forwardToOpenDesk } from "./api-proxy.ts";
import type { WebAssets } from "./web-assets.ts";

function pageHeaders(serverOrigin: string): Record<string, string> {
  return {
    "content-security-policy": [
      "default-src 'none'",
      "script-src 'self'",
      "style-src 'self'",
      "img-src 'self' data:",
      `connect-src 'self' ${serverOrigin.replace(/^http/, "ws")}`,
      "base-uri 'none'",
      "form-action 'self'",
      "frame-ancestors 'none'",
    ].join("; "),
    "cache-control": "no-store",
    "x-content-type-options": "nosniff",
  };
}

export function serveSite(serverOrigin: string, assets: WebAssets, port: number) {
  const headers = pageHeaders(serverOrigin);
  return Bun.serve({
    hostname: "localhost",
    port,
    fetch(request) {
      const { pathname } = new URL(request.url);
      if (pathname.startsWith("/api/")) return forwardToOpenDesk(request, serverOrigin);
      const asset = assets.get(
        pathname === "/" || pathname === "/add" ? "index.html" : pathname.slice(1),
      );
      return asset ? new Response(asset, { headers }) : new Response(null, { status: 404 });
    },
    error: () => new Response(null, { status: 502 }),
  });
}
