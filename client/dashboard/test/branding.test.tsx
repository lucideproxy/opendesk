import { resetSdk } from "./support/fake-sdk.ts";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import type { Branding } from "@opendesk/protocol";
import { json, refusal, serve } from "./support/fake-server.ts";
import { button, cleanup, click, find, render, see, settle, until } from "./support/ui.tsx";

const { App } = await import("../src/app.tsx");
const { auth } = await import("../src/api/auth.ts");
const { accentVariables } = await import("../src/lib/accent.ts");

const branding: Branding = {
  accent: "#0a7d55",
  logo: "/branding/logo?v=abc123",
  helpUrl: "https://help.example/remote",
  downloads: { mac: "https://files.example/mac.zip", windows: null },
};
const user = { id: "user-1", email: "robin@example.com" };

async function openApp(options: { signedIn: boolean; branding?: Branding }): Promise<void> {
  window.history.replaceState(null, "", "/machines");
  serve({
    "GET /api/config": () =>
      json({
        name: "Acme Remote",
        routes: ["direct"],
        signup: false,
        email: false,
        ...(options.branding && { branding: options.branding }),
      }),
    "GET /api/auth/get-session": () =>
      json(options.signedIn ? { user, session: { id: "session-1", userId: user.id } } : null),
    "GET /api/machines": () => json([]),
    "POST /api/devices": () => json({}, 201),
  });
  await render(<App />);
  await settle(() => auth.$store.notify("$sessionSignal"));
}

const variable = (name: string) => document.documentElement.style.getPropertyValue(name);
const logo = () => document.querySelector("img")?.getAttribute("src");

beforeEach(resetSdk);
afterEach(async () => {
  await cleanup();
  document.head.replaceChildren();
});

describe("a branded server", () => {
  test("shows its name, logo, color and help before signing in", async () => {
    await openApp({ signedIn: false, branding });
    await see("Sign in to Acme Remote");
    expect(document.title).toBe("Sign in - Acme Remote");
    expect(logo()).toBe("/branding/logo?v=abc123");
    expect(variable("--primary")).toBe("#0a7d55");
    const help = find("a", "Help");
    expect(help.getAttribute("href")).toBe("https://help.example/remote");
    expect(help.getAttribute("rel")).toBe("noopener noreferrer");
    await cleanup();
    expect(variable("--primary")).toBe("");
  });

  test("keeps them after signing in and offers its installers", async () => {
    await openApp({ signedIn: true, branding });
    await see("No machines yet");
    await see("Install Acme Remote on a computer");
    expect(find("header a", "Acme Remote").querySelector("img")).not.toBeNull();
    expect(find("a", "Download Acme Remote for Mac").getAttribute("href")).toBe(
      "https://files.example/mac.zip",
    );
    expect(() => find("a", "Download Acme Remote for Windows")).toThrow();
    await click(button("Account"));
    await until(() => document.querySelector('[role="menu"]') !== null, "the account menu");
    expect(find('[role="menuitem"]', "Help").getAttribute("href")).toBe(
      "https://help.example/remote",
    );
  });
});

test("a server without branding keeps the standard look", async () => {
  await openApp({ signedIn: false });
  await see("Sign in to Acme Remote");
  expect(logo()).toBeUndefined();
  expect(document.querySelector(".ui-logo")).not.toBeNull();
  expect(variable("--primary")).toBe("");
  expect(() => find("a", "Help")).toThrow();
});

test("a failed start still shows the name the page was served with", async () => {
  const meta = document.createElement("meta");
  meta.name = "application-name";
  meta.content = "Acme Remote";
  document.head.append(meta);
  serve({ "GET /api/config": () => refusal(500, "internal", "Out of order.") });
  await render(<App />);
  await see("Can't load Acme Remote");
});

function luminance(hex: string): number {
  const [red = 0, green = 0, blue = 0] = [1, 3, 5].map((at) => {
    const share = Number.parseInt(hex.slice(at, at + 2), 16) / 255;
    return share <= 0.04045 ? share / 12.92 : ((share + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

function contrast(one = "", other = ""): number {
  const [light = 0, dark = 0] = [luminance(one), luminance(other)].toSorted((a, b) => b - a);
  return (light + 0.05) / (dark + 0.05);
}

describe("accent colors", () => {
  test.each(["#000000", "#0a1a5c", "#c00000", "#2f6bff", "#808080", "#ffd400", "#ffffff"])(
    "%s stays readable",
    (accent) => {
      const colors = accentVariables(accent);
      expect(contrast(colors["--primary-foreground"], colors["--primary"])).toBeGreaterThanOrEqual(
        4.5,
      );
      expect(contrast(colors["--primary"], "#121018")).toBeGreaterThanOrEqual(2.5);
      expect(contrast(colors["--brand"], "#08070c")).toBeGreaterThanOrEqual(4.5);
      for (const color of Object.values(colors)) expect(color).toMatch(/^#[0-9a-f]{6}$/);
    },
  );
});
