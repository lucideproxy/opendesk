import { describe, expect, test } from "bun:test";
import { createClientAddress } from "../src/client-address.ts";
import { readSettings } from "../src/settings.ts";

function addressSeen(proxies: string, peer: string | null, forwarded?: string): string {
  const { trustedProxies } = readSettings({
    PUBLIC_ORIGIN: "https://desk.example",
    AUTH_SECRET: "address-test-secret-0123456789abcdef",
    DIDIDESK_TRUSTED_PROXIES: proxies,
  });
  const headers: Record<string, string> = forwarded ? { "x-forwarded-for": forwarded } : {};
  const request = new Request("http://server.test/", { headers });
  return createClientAddress(trustedProxies, () => peer)(request);
}

describe("client address", () => {
  test("ignores forwarding headers without a trusted proxy", () => {
    expect(addressSeen("", "198.51.100.7", "203.0.113.1")).toBe("198.51.100.7");
    expect(addressSeen("10.0.0.1", "198.51.100.7", "203.0.113.1")).toBe("198.51.100.7");
  });

  test("reads the last address a trusted proxy added, not one the client invented", () => {
    expect(addressSeen("10.0.0.1", "10.0.0.1", "6.6.6.6, 203.0.113.1")).toBe("203.0.113.1");
  });

  test("walks back through a chain of trusted proxies", () => {
    const proxies = "10.0.0.0/8, 2001:db8::/32";
    expect(addressSeen(proxies, "10.0.0.1", "203.0.113.1, 2001:db8::5, 10.9.9.9")).toBe(
      "203.0.113.1",
    );
  });

  test("treats IPv4 written as IPv6 as the same proxy", () => {
    expect(addressSeen("10.0.0.1", "::ffff:10.0.0.1", "203.0.113.1")).toBe("203.0.113.1");
  });

  test("keeps the proxy address when the header is missing or garbage", () => {
    expect(addressSeen("10.0.0.1", "10.0.0.1")).toBe("10.0.0.1");
    expect(addressSeen("10.0.0.1", "10.0.0.1", "203.0.113.1, nonsense")).toBe("10.0.0.1");
    expect(addressSeen("10.0.0.1", null, "203.0.113.1")).toBe("unknown");
  });
});
