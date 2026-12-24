import { afterEach, beforeEach, describe, expect, mock, test } from "bun:test";
import { json, serve } from "./support/fake-server.ts";
import { button, cleanup, click, find, render, see, until } from "./support/ui.tsx";

const { VerifyEmail } = await import("../src/screens/verify-email.tsx");

const VERIFY = "POST /api/auth/verify-email";

beforeEach(() => window.history.replaceState(null, "", "/verify-email#test-token"));
afterEach(cleanup);

describe("confirming an email address", () => {
  test("waits for a click before it uses the link", async () => {
    const calls = serve({ [VERIFY]: () => json({ status: true, user: null }) });
    const confirmed = mock(() => Promise.resolve());
    await render(<VerifyEmail onConfirmed={confirmed} />);
    expect(window.location.hash).toBe("");
    expect(calls).toEqual([]);
    await click(button("Confirm"));
    await until(() => confirmed.mock.calls.length > 0, "the confirmation");
    expect(calls).toMatchObject([
      { path: "/api/auth/verify-email", body: { token: "test-token" } },
    ]);
  });

  test("offers sign-in when the link no longer works", async () => {
    serve({ [VERIFY]: () => json({ code: "TOKEN_EXPIRED", message: "Token expired" }, 401) });
    await render(<VerifyEmail onConfirmed={() => Promise.resolve()} />);
    await click(button("Confirm"));
    await see("This link no longer works.");
    expect(find("a", "Sign in").getAttribute("href")).toBe("/machines");
  });
});
