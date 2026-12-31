import { afterEach, describe, expect, mock, test } from "bun:test";
import { type Call, json, serve } from "./support/fake-server.ts";
import { button, cleanup, click, field, render, see, text, type } from "./support/ui.tsx";

const { SignIn } = await import("../src/screens/sign-in.tsx");

async function createAccount(signupStillOpen: boolean) {
  const changed = mock(() => Promise.resolve());
  serve({
    "POST /api/auth/sign-up/email": () => json({ message: "User already exists" }, 422),
    "GET /api/config": () =>
      json({ name: "OpenDesk", routes: [], signup: signupStillOpen, email: false }),
  });
  await render(
    <SignIn name="OpenDesk" signupAllowed sendsEmail={false} onSignupChanged={changed} />,
  );
  await click(button("Create an account"));
  await type(field("Name"), "Robin");
  await type(field("Email"), "robin@example.com");
  await type(field("Password"), "test-password-for-fake-server");
  await click(button("Create account"));
  return changed;
}

afterEach(cleanup);

describe("signing up", () => {
  test("falls back to signing in when sign-up has closed meanwhile", async () => {
    const changed = await createAccount(false);
    await see("Sign-up has closed on this server.");
    expect(button("Sign in")).toBeDefined();
    expect(changed).toHaveBeenCalled();
  });

  test("keeps the form for any other refusal", async () => {
    const changed = await createAccount(true);
    await see("User already exists");
    expect(button("Create account")).toBeDefined();
    expect(text()).not.toContain("Sign-up has closed");
    expect(changed).not.toHaveBeenCalled();
  });

  test("is not offered when the server has it off", async () => {
    await render(
      <SignIn
        name="OpenDesk"
        signupAllowed={false}
        sendsEmail={false}
        onSignupChanged={() => Promise.resolve()}
      />,
    );
    expect(text()).not.toContain("Create an account");
    expect(text()).not.toContain("Forgot password?");
  });
});

const EMAIL = "robin@example.com";
const CONFIRMATION = "POST /api/auth/send-verification-email";
const RESET = "POST /api/auth/request-password-reset";

function sentTo(calls: Call[], path: string): unknown[] {
  return calls.filter((call) => `${call.method} ${call.path}` === path).map(({ body }) => body);
}

async function renderWithEmail(signupAllowed: boolean): Promise<void> {
  const props = { signupAllowed, sendsEmail: true, onSignupChanged: () => Promise.resolve() };
  await render(<SignIn name="OpenDesk" {...props} />);
}

describe("a server that sends email", () => {
  test("asks a new account to confirm its address", async () => {
    const calls = serve({
      "POST /api/auth/sign-up/email": () => json({ token: null, user: { email: EMAIL } }),
      [CONFIRMATION]: () => json({ status: true }),
    });
    await renderWithEmail(true);
    await click(button("Create an account"));
    await type(field("Name"), "Robin");
    await type(field("Email"), EMAIL);
    await type(field("Password"), "test-password-for-fake-server");
    await click(button("Create account"));
    await see(`Open the link we sent to ${EMAIL}.`);
    expect(sentTo(calls, CONFIRMATION)).toEqual([]);
    await click(button("Send again"));
    await see("Sent");
    expect(sentTo(calls, CONFIRMATION)).toEqual([{ email: EMAIL }]);
  });

  test("sends the link when someone signs in before confirming", async () => {
    const calls = serve({
      "POST /api/auth/sign-in/email": () =>
        json({ code: "EMAIL_NOT_VERIFIED", message: "Email not verified" }, 403),
      [CONFIRMATION]: () => json({ status: true }),
    });
    await renderWithEmail(false);
    await type(field("Email"), EMAIL);
    await type(field("Password"), "test-password-for-fake-server");
    await click(button("Sign in"));
    await see(`Open the link we sent to ${EMAIL}.`);
    expect(sentTo(calls, CONFIRMATION)).toEqual([{ email: EMAIL }]);
    await click(button("Back to sign in"));
    expect(button("Sign in")).toBeDefined();
  });

  test("sends a reset link without saying whether the account exists", async () => {
    const calls = serve({ [RESET]: () => json({ status: true }) });
    await renderWithEmail(false);
    await click(button("Forgot password?"));
    await type(field("Email"), ` ${EMAIL} `);
    await click(button("Send link"));
    await see(`If ${EMAIL} has an account, a link is on its way.`);
    expect(sentTo(calls, RESET)).toEqual([{ email: EMAIL }]);
  });
});

test.each(["hashed", "ip"] as const)("discloses %s security logs before sign-in", async (mode) => {
  await render(
    <SignIn
      name="OpenDesk"
      signupAllowed
      sendsEmail={false}
      onSignupChanged={() => Promise.resolve()}
      securityEvents={mode}
    />,
  );
  expect(text()).toContain("to detect abuse");
  expect(text().includes("IP address")).toBe(mode === "ip");
});
