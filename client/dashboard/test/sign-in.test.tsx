import { afterEach, describe, expect, mock, test } from "bun:test";
import { type Call, json, serve } from "./support/fake-server.ts";
import { button, cleanup, click, field, render, see, settle, text, type } from "./support/ui.tsx";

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

test("a protected server uses one proof per attempt and switches actions", async () => {
  type Options = {
    action: string;
    sitekey: string;
    callback: (token: string) => void;
    "expired-callback": () => void;
  };
  const widgets: Options[] = [];
  const reset = mock(() => undefined);
  const remove = mock(() => undefined);
  Object.defineProperty(window, "turnstile", {
    configurable: true,
    value: {
      render: (_host: HTMLElement, opts: Options) => String(widgets.push(opts)),
      reset,
      remove,
    },
  });
  try {
    const calls = serve({
      "POST /api/auth/sign-in/email": () => json({ code: "NO", message: "Unable to sign in" }, 403),
      "POST /api/auth/sign-up/email": () => json({ message: "Try another address" }, 422),
      "GET /api/config": () =>
        json({ name: "Desk", routes: [], signup: true, email: false, turnstileSiteKey: "example" }),
    });
    await render(
      <SignIn
        name="Desk"
        signupAllowed
        sendsEmail={false}
        turnstileSiteKey="example"
        onSignupChanged={async () => {}}
      />,
    );
    expect(widgets.at(-1)).toMatchObject({ action: "login", sitekey: "example" });
    await type(field("Email"), "robin@example.com");
    await type(field("Password"), "password-for-fake-server");
    await click(button("Sign in"));
    expect(calls).toHaveLength(0);
    await settle(() => widgets.at(-1)?.callback("first"));
    await click(button("Sign in"));
    await see("Unable to sign in");
    expect(calls[0]?.headers.get("x-opendesk-turnstile")).toBe("first");
    expect(reset).toHaveBeenCalledTimes(1);
    await click(button("Sign in"));
    expect(calls).toHaveLength(1);
    const login = widgets.at(-1);
    await click(button("Create an account"));
    expect(widgets.at(-1)?.action).toBe("signup");
    expect(remove).toHaveBeenCalled();
    await type(field("Name"), "Robin");
    await type(field("Email"), "robin@example.com");
    await type(field("Password"), "password-for-fake-server");
    await settle(() => login?.callback("stale"));
    await click(button("Create account"));
    expect(calls).toHaveLength(1);
    await settle(() => widgets.at(-1)?.callback("expired"));
    await settle(() => widgets.at(-1)?.["expired-callback"]());
    await click(button("Create account"));
    expect(calls).toHaveLength(1);
    await settle(() => widgets.at(-1)?.callback("second"));
    await click(button("Create account"));
    await see("Try another address");
    expect(calls[1]?.headers.get("x-opendesk-turnstile")).toBe("second");
  } finally {
    await cleanup();
    Reflect.deleteProperty(window, "turnstile");
  }
});

test("the previous origin links to the designated site without showing a password form", async () => {
  await render(
    <SignIn
      name="Desk"
      signupAllowed={false}
      sendsEmail={false}
      signInOrigin="https://desk.example"
      onSignupChanged={async () => {}}
    />,
  );
  expect(document.querySelector("a")?.href).toBe("https://desk.example/machines");
  expect(document.querySelector("input")).toBeNull();
});

test("sign-in on the new domain preserves only valid add-computer fragments", async () => {
  const code = "#login=7KQ2M.ABCDE" + "a".repeat(38);
  for (const hostLogin of [code, "#access_token=invalid", code + "&next=example"]) {
    await render(
      <SignIn
        name="Desk"
        signupAllowed={false}
        sendsEmail={false}
        signInOrigin="https://desk.example"
        hostLogin={hostLogin}
        onSignupChanged={async () => {}}
      />,
    );
    expect(document.querySelector("a")?.href).toBe(
      hostLogin === code ? "https://desk.example/add" + code : "https://desk.example/machines",
    );
  }
});
