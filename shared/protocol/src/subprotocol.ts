export const SIGNALING_PROTOCOL = "dididesk.v1";
const AUTH_PREFIX = "auth.";

export function signalingProtocols(token: string): string[] {
  return [SIGNALING_PROTOCOL, `${AUTH_PREFIX}${token}`];
}

export function readSignalingToken(header: string | null | undefined): string | null {
  const values = (header ?? "").split(",").map((value) => value.trim());
  if (!values.includes(SIGNALING_PROTOCOL)) return null;
  const auth = values.find((value) => value.startsWith(AUTH_PREFIX));
  return auth ? auth.slice(AUTH_PREFIX.length) : null;
}
