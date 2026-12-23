import type { Route, RouteFailure } from "@dididesk/react";

export const ROUTE_NAMES: Record<Route, string> = {
  cloudflare: "Cloudflare relay",
  coturn: "Coturn relay",
  direct: "Direct",
};

export const ROUTE_PHRASES: Record<Route, string> = {
  cloudflare: "the Cloudflare relay",
  coturn: "the coturn relay",
  direct: "a direct connection",
};

export const ROUTE_FAILURES: Record<RouteFailure, string> = {
  timeout: "No answer in time",
  "connection-failed": "Couldn't connect",
  "route-unavailable": "Not available here",
  "relay-limit": "Relay limit reached",
};
