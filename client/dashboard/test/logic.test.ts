import { describe, expect, test } from "bun:test";
import { browserLabel } from "../src/lib/browser-label.ts";
import { formatAgo } from "../src/lib/format.ts";
import { matchPage } from "../src/lib/router.ts";

describe("last seen", () => {
  const now = Date.UTC(2026, 11, 22, 12);

  test("uses the largest unit that fits", () => {
    expect(formatAgo(now - 20_000, now)).toBe("just now");
    expect(formatAgo(now - 5 * 60_000, now)).toBe("5 minutes ago");
    expect(formatAgo(now - 3 * 86_400_000, now)).toBe("3 days ago");
  });
});

describe("routing", () => {
  test("maps paths to screens", () => {
    expect(matchPage("/")).toEqual({ name: "machines" });
    expect(matchPage("/machines")).toEqual({ name: "machines" });
    expect(matchPage("/verify-email")).toEqual({ name: "verify-email" });
    expect(matchPage("/machines/abc")).toEqual({ name: "not-found" });
    expect(matchPage("/add")).toEqual({ name: "pair" });
    expect(matchPage("/pair")).toEqual({ name: "pair" });
    expect(matchPage("/reset-password")).toEqual({ name: "reset-password" });
    expect(matchPage("/connect/abc")).toEqual({ name: "viewer", machineId: "abc" });
    expect(matchPage("/authorize/abc")).toEqual({ name: "not-found" });
    expect(matchPage("/connect")).toEqual({ name: "not-found" });
    expect(matchPage("/settings/extra/deep")).toEqual({ name: "not-found" });
  });
});

describe("browser label", () => {
  test("names the browser and system the way a person would", () => {
    const mac = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36";
    expect(browserLabel(`${mac} Chrome/140.0 Safari/537.36`)).toBe("Chrome on macOS");
    expect(browserLabel(`${mac} Version/19.0 Safari/605.1.15`)).toBe("Safari on macOS");
    const phone = "Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X)";
    expect(browserLabel(`${phone} CriOS/140.0 Safari/604.1`)).toBe("Chrome on iPhone");
    expect(browserLabel("curl/8")).toBe("Browser");
  });

  test("tells an iPad from the Mac it claims to be", () => {
    const safari =
      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Version/19.0 Safari/605.1.15";
    expect(browserLabel(safari, 5)).toBe("Safari on iPad");
    expect(browserLabel(safari, 0)).toBe("Safari on macOS");
    expect(browserLabel("Mozilla/5.0 (Windows NT 10.0) Chrome/140.0", 10)).toBe(
      "Chrome on Windows",
    );
  });
});
