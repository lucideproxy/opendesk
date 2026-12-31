import { DEVICE_KEY, resetSdk, sessions } from "./support/fake-sdk.ts";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { proveHost } from "@opendesk/grants";
import { parseHostLogin } from "@opendesk/protocol";
import { type Call, json, refusal, serve } from "./support/fake-server.ts";
import {
  button,
  choose,
  cleanup,
  click,
  field,
  find,
  render,
  see,
  settle,
  text,
  type,
  until,
} from "./support/ui.tsx";

const { App } = await import("../src/app.tsx");
const { auth } = await import("../src/api/auth.ts");

const EMAIL = "robin@example.com";
const studio = {
  id: "machine-0000000001",
  name: "Studio Mac",
  platform: "macos",
  hostKey: "H".repeat(42) + "A",
  online: true,
  lastSeenAt: null,
};

function accountServer() {
  const account = { session: null as string | null, failing: false };
  const user = { id: "user-1", email: EMAIL };
  const whenSignedIn = (answer: () => Response) => () =>
    account.session ? answer() : refusal(401, "unauthorized", "sign in first");
  const calls = serve({
    "GET /api/config": () =>
      json({ name: "OpenDesk", routes: ["direct"], signup: false, email: false }),
    "GET /api/auth/get-session": () =>
      account.failing
        ? json({ message: "Out of order." }, 500)
        : json(account.session && { user, session: { id: account.session, userId: user.id } }),
    "POST /api/auth/sign-in/email": (body) => {
      if ((body as { password: string }).password !== "right-test-password") {
        return json({ message: "Invalid email or password" }, 401);
      }
      account.session = crypto.randomUUID();
      return json({ token: null, user });
    },
    "POST /api/auth/sign-out": () => {
      account.session = null;
      return json({ success: true });
    },
    "GET /api/machines": whenSignedIn(() => json([studio])),
    "GET /api/projects": whenSignedIn(() => json([])),
    "POST /api/devices": whenSignedIn(() => json({}, 201)),
    "GET /api/devices": whenSignedIn(() =>
      json([{ key: DEVICE_KEY, label: "Chrome on macOS", createdAt: 0 }]),
    ),
    [`DELETE /api/devices/${DEVICE_KEY}`]: whenSignedIn(() => {
      account.session = null;
      return new Response(null, { status: 204 });
    }),
  });
  return { account, calls };
}

async function idle(): Promise<void> {
  for (let turn = 0; turn < 20; turn += 1) await settle();
}

async function openApp(path: string): Promise<void> {
  window.history.replaceState(null, "", path);
  await render(<App />);
  await settle(() => auth.$store.notify("$sessionSignal"));
  await idle();
  await see("Sign in to OpenDesk");
}

async function signIn(password = "right-test-password"): Promise<void> {
  await type(field("Email"), EMAIL);
  await type(field("Password"), password);
  await click(button("Sign in"));
}

function count(calls: Call[], method: string, path: string): number {
  return calls.filter((call) => call.method === method && call.path === path).length;
}

const registrations = (calls: Call[]) => count(calls, "POST", "/api/devices");
const sessionChecks = (calls: Call[]) => count(calls, "GET", "/api/auth/get-session");

beforeEach(() => {
  resetSdk();
  window.sessionStorage.clear();
});
afterEach(cleanup);

test("keeps asking for the confirmation while the session is checked again", async () => {
  window.history.replaceState(null, "", "/machines");
  let accounts = 0;
  const calls = serve({
    "GET /api/auth/get-session": () => json(null),
    "GET /api/config": () =>
      json({ name: "OpenDesk", routes: ["direct"], signup: accounts === 0, email: true }),
    "POST /api/auth/sign-up/email": () => {
      accounts += 1;
      return json({ token: null, user: { email: "robin@example.com" } });
    },
  });

  await render(<App />);
  await see("Sign in to OpenDesk");
  await click(button("Create an account"));
  await type(field("Name"), "Robin");
  await type(field("Email"), "robin@example.com");
  await type(field("Password"), "test-password-for-fake-server");
  const before = sessionChecks(calls);
  await click(button("Create account"));
  await see("Check your email");
  for (let attempt = 0; attempt < 50 && sessionChecks(calls) === before; attempt += 1)
    await settle();
  await settle();
  expect(sessionChecks(calls)).toBeGreaterThan(before);
  expect(text()).toContain("Open the link we sent to robin@example.com.");
});

test("offers to try again, not to sign in, when the first session check fails", async () => {
  window.history.replaceState(null, "", "/machines");
  const { session } = auth.$store.atoms;
  if (!session) throw new Error("no session atom");
  session.set({ ...session.get(), isPending: true });
  const { account } = accountServer();
  account.session = crypto.randomUUID();
  account.failing = true;
  await render(<App />);
  await settle(() => auth.$store.notify("$sessionSignal"));
  await see("Can't load OpenDesk");
  expect(text()).not.toContain("Sign in");
  account.failing = false;
  await click(button("Try again"));
  await see("Studio Mac");
});

describe("signing in", () => {
  test("registers this browser once, and again after signing out and in", async () => {
    const { calls } = accountServer();
    await openApp("/machines");
    expect(registrations(calls)).toBe(0);
    await signIn();
    await see("Studio Mac");
    await until(() => registrations(calls) === 1, "the registration");

    await click(find("a", "Settings"));
    await see("Signed-in devices");
    await see("Chrome on macOS");
    expect(registrations(calls)).toBe(1);

    await choose("Account", "Sign out");
    await see("Sign in to OpenDesk");
    await signIn();
    await until(() => registrations(calls) === 2, "another registration");
  });

  test("connects right away from a browser the account has never seen", async () => {
    accountServer();
    await openApp(`/connect/${studio.id}`);
    expect(sessions).toEqual([]);
    await signIn();
    await until(() => sessions.some((session) => !session.closed), "a session");
    expect(window.location.pathname).toBe(`/connect/${studio.id}`);
    expect(sessions.at(-1)?.options.hostKey).toBe(studio.hostKey);
  });

  test("goes back to connecting after access was lost", async () => {
    const { calls } = accountServer();
    await openApp(`/connect/${studio.id}`);
    await signIn();
    await until(() => sessions.some((session) => !session.closed), "a session");
    const lost = sessions.at(-1);
    await settle(() => lost?.emit("state", { status: "closed", reason: "unauthorized" }));
    await see("This browser lost access");
    await click(button("Sign in again"));
    await see("Sign in to OpenDesk");
    expect(lost?.closed).toBe(true);
    await signIn();
    await until(() => sessions.some((session) => !session.closed), "a new session");
    expect(registrations(calls)).toBe(2);
  });

  test("shows the sign-in screen, after one check, when it was signed out elsewhere", async () => {
    const { account, calls } = accountServer();
    await openApp("/machines");
    await signIn();
    await see("Studio Mac");
    const before = sessionChecks(calls);
    account.session = null;
    await click(find("a", "Settings"));
    await see("Sign in to OpenDesk");
    expect(text()).not.toContain("sign in first");
    await idle();
    expect(count(calls, "GET", "/api/projects")).toBeGreaterThan(0);
    expect(count(calls, "GET", "/api/devices")).toBeGreaterThan(0);
    expect(sessionChecks(calls)).toBe(before + 1);
  });

  test("shows the sign-in screen after this browser is removed", async () => {
    const { calls } = accountServer();
    await openApp("/settings");
    await signIn();
    await see("Chrome on macOS");
    await click(button("Remove Chrome on macOS"));
    await see("This signs you out here.");
    await click(button("Remove"));
    await see("Sign in to OpenDesk");
    expect(count(calls, "DELETE", `/api/devices/${DEVICE_KEY}`)).toBe(1);
  });

  test("does not check the session over a wrong password", async () => {
    const { calls } = accountServer();
    await openApp("/machines");
    const before = sessionChecks(calls);
    await signIn("wrong-test-password");
    await see("Invalid email or password");
    await idle();
    expect(sessionChecks(calls)).toBe(before);
  });
});

async function signUp(): Promise<void> {
  await click(button("Create an account"));
  await type(field("Name"), "Robin");
  await type(field("Email"), EMAIL);
  await type(field("Password"), "right-test-password");
  await click(button("Create account"));
}

async function openConfirmationInTheSameTab(): Promise<void> {
  await see("Check your email");
  await cleanup();
  window.history.replaceState(null, "", "/verify-email#test-token");
  await render(<App />);
  await click(button("Confirm"));
}

async function expectConfirmStep(calls: Call[]): Promise<void> {
  await see("Add Studio Mac?");
  await idle();
  expect(window.location.href).toBe("https://desk.example.com/add");
  expect(count(calls, "POST", "/api/pairings/pairing-00000001/claim")).toBe(0);
  expect(JSON.stringify(calls)).not.toContain("ABCDE");
  expect(JSON.stringify(Object.entries(window.localStorage))).not.toContain("ABCDE");
  expect(window.sessionStorage.length).toBe(0);
}

describe("opening a host sign-in link while signed out", () => {
  const CODE = "#login=7KQ2M.ABCDE" + "a".repeat(38);
  const LINK = `/add${CODE}`;
  const user = { id: "user-1", email: EMAIL };

  beforeEach(() => {
    const { session } = auth.$store.atoms;
    if (!session) throw new Error("no session atom");
    session.set({ ...session.get(), data: null });
  });

  async function pairingServer(sendsEmail: boolean) {
    const code = parseHostLogin(CODE);
    if (!code) throw new Error("test code is invalid");
    const { id: machineId, hostKey, name } = studio;
    const machine = { machineId, hostKey, name, platform: "macos" as const };
    const hostProof = await proveHost(code, machine);
    let confirmed = !sendsEmail;
    let signedIn = false;
    const enter = () => {
      signedIn = confirmed;
      return confirmed
        ? json({ token: null, user })
        : json({ code: "EMAIL_NOT_VERIFIED", message: "Email not verified" }, 403);
    };
    return serve({
      "GET /api/config": () =>
        json({ name: "OpenDesk", routes: ["direct"], signup: true, email: sendsEmail }),
      "GET /api/auth/get-session": () =>
        json(signedIn ? { user, session: { id: "session-link", userId: user.id } } : null),
      "POST /api/auth/sign-in/email": enter,
      "POST /api/auth/sign-up/email": () => {
        signedIn = confirmed;
        return json({ token: null, user });
      },
      "POST /api/auth/send-verification-email": () => json({ status: true }),
      "POST /api/auth/verify-email": () => {
        confirmed = true;
        signedIn = true;
        return json({ status: true, user: null });
      },
      "GET /api/machines": () => json([]),
      "POST /api/devices": () => json({}, 201),
      "POST /api/pairings/lookup": () =>
        json({ pairingId: "pairing-00000001", userId: user.id, ...machine, hostProof }),
    });
  }

  test("asks to add the computer after signing in", async () => {
    const calls = await pairingServer(false);
    await openApp(LINK);
    expect(window.location.hash).toBe("");
    await signIn();
    await expectConfirmStep(calls);
  });

  test("asks to add the computer after signing up", async () => {
    const calls = await pairingServer(false);
    await openApp(LINK);
    await signUp();
    await expectConfirmStep(calls);
  });

  test("asks to add the computer after a new account confirms its email in the same tab", async () => {
    const calls = await pairingServer(true);
    await openApp(LINK);
    await signUp();
    await openConfirmationInTheSameTab();
    await expectConfirmStep(calls);
  });

  test("asks to add the computer after an existing account confirms its email in the same tab", async () => {
    const calls = await pairingServer(true);
    await openApp(LINK);
    expect(window.location.hash).toBe("");
    await signIn();
    await openConfirmationInTheSameTab();
    await expectConfirmStep(calls);
  });

  test("resumes in the original tab after verification elsewhere", async () => {
    const calls = await pairingServer(true);
    await openApp(LINK);
    await signUp();
    await see("return to this tab");
    await fetch("/api/auth/verify-email", { method: "POST" });
    await settle(() => auth.$store.notify("$sessionSignal"));
    await expectConfirmStep(calls);
  });

  test("goes to the machines after confirming an email without a link", async () => {
    await pairingServer(true);
    await openApp("/machines");
    await signUp();
    await openConfirmationInTheSameTab();
    await until(() => window.location.pathname === "/machines", "the machines");
  });
});
