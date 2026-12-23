import { resetSdk } from "./support/fake-sdk.ts";
import { afterEach, beforeEach, expect, test } from "bun:test";
import { json, serve } from "./support/fake-server.ts";
import { button, cleanup, click, field, render, see, settle, text, type } from "./support/ui.tsx";

const { App } = await import("../src/app.tsx");

beforeEach(resetSdk);
afterEach(cleanup);

test("keeps asking for the confirmation while the session is checked again", async () => {
  window.history.replaceState(null, "", "/machines");
  let accounts = 0;
  const calls = serve({
    "GET /api/auth/get-session": () => json(null),
    "GET /api/config": () =>
      json({ name: "Dididesk", routes: ["direct"], signup: accounts === 0, email: true }),
    "POST /api/auth/sign-up/email": () => {
      accounts += 1;
      return json({ token: null, user: { email: "robin@example.com" } });
    },
  });
  const sessionChecks = () => calls.filter(({ path }) => path.endsWith("/get-session")).length;

  await render(<App />);
  await see("Sign in to Dididesk");
  await click(button("Create an account"));
  await type(field("Name"), "Robin");
  await type(field("Email"), "robin@example.com");
  await type(field("Password"), "test-password-for-fake-server");
  const before = sessionChecks();
  await click(button("Create account"));
  await see("Check your email");
  for (let attempt = 0; attempt < 50 && sessionChecks() === before; attempt += 1) await settle();
  await settle();
  expect(sessionChecks()).toBeGreaterThan(before);
  expect(text()).toContain("Open the link we sent to robin@example.com.");
});
