import { DidideskError } from "./errors.ts";

const LOOPBACK = /^(localhost|.+\.localhost|127(\.\d+){3}|\[::1\])$/;

function isBlockedAsMixedContent({ protocol, hostname }: URL): boolean {
  if (protocol === "https:" || LOOPBACK.test(hostname)) return false;
  return typeof location !== "undefined" && location.protocol === "https:";
}

export function serverEndpoint(serverUrl: string | URL, path: string): URL {
  let base: URL;
  try {
    base = new URL(serverUrl);
  } catch (cause) {
    throw new DidideskError("invalid-options", "serverUrl is not an absolute URL", { cause });
  }
  if (base.protocol !== "https:" && base.protocol !== "http:") {
    throw new DidideskError("invalid-options", "serverUrl must use http or https");
  }
  if (isBlockedAsMixedContent(base)) {
    throw new DidideskError(
      "invalid-options",
      "This page uses HTTPS, so serverUrl must start with https:// too",
    );
  }
  base.search = "";
  base.hash = "";
  if (!base.pathname.endsWith("/")) base.pathname += "/";
  return new URL(path, base);
}

export function signalingEndpoint(serverUrl: string | URL, machineId: string): URL {
  const url = serverEndpoint(serverUrl, `api/signal/${machineId}`);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  url.searchParams.set("role", "viewer");
  return url;
}
