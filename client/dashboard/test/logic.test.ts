import { describe, expect, test } from "bun:test";
import { browserLabel } from "../src/lib/browser-label.ts";
import { codeProblem, formatCodeInput } from "../src/lib/code-input.ts";
import { formatAgo } from "../src/lib/format.ts";
import { matchPage } from "../src/lib/router.ts";

describe("code input", () => {
  test("groups pasted, lowercase and dashed codes", () => {
    const pasted = " 7kq2m abcde-fghjk\nmnpqr ";
    expect(formatCodeInput(pasted, pasted.length).value).toBe("7KQ2M-ABCDE-FGHJK-MNPQR");
  });

  test("reads lookalike letters the way the host does", () => {
    expect(formatCodeInput("oil", 3).value).toBe("011");
  });

  test("keeps the caret after the character that was typed, across separators", () => {
    expect(formatCodeInput("ABCDEF", 6)).toEqual({ value: "ABCDE-F", caret: 7 });
    expect(formatCodeInput("ABXCDE-F", 3)).toEqual({ value: "ABXCD-EF", caret: 3 });
    expect(formatCodeInput("ABCDE", 5)).toEqual({ value: "ABCDE", caret: 5 });
  });

  test("explains what is wrong with an incomplete code", () => {
    expect(codeProblem("", 20)).toBe("Enter the code.");
    expect(codeProblem("ABCDE-FGHJK-MNPQR-STVW", 20)).toContain("1 is missing");
    expect(codeProblem("ABCDE-FGHJK-MNPQR-STVWXY", 20)).toContain("This one has 21");
    expect(codeProblem("ABCDU-FGHJK-MNPQR-STVWX", 20)).toContain("letter U");
    expect(codeProblem("abcde fghjk mnpqr stvwx", 20)).toBeNull();
  });
});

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
