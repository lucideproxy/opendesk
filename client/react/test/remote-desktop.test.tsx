import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import type { RemoteDesktopHandle, SessionState } from "../src/index.ts";
import { Activity, act, createRef, type ReactNode, StrictMode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { connectFailure, onlySession, openSessions, sessions } from "./support/fake-sdk.ts";

const { RemoteDesktop, OpenDeskError, DEFAULT_SETTINGS } = await import("../src/index.ts");
type Props = Parameters<typeof RemoteDesktop>[0];

let root: Root;
let host: HTMLDivElement;

const props: Props = {
  serverUrl: "https://desk.example.com",
  machineId: "machine-0000000001",
  hostKey: "k".repeat(43),
  getGrant: () => Promise.resolve("grant"),
};

function settle(work: () => void): Promise<void> {
  return act(() => {
    work();
    return Promise.resolve();
  });
}

function render(node: ReactNode): Promise<void> {
  return settle(() => root.render(<StrictMode>{node}</StrictMode>));
}

function focusSurfaceAsTheSdkAllows(): void {
  surface().tabIndex = 0;
  surface().focus();
  expect(document.activeElement).toBe(surface());
}

function surface(): HTMLElement {
  const element = host.querySelector<HTMLElement>('[role="application"]');
  if (!element) throw new Error("no input surface");
  return element;
}

beforeEach(() => {
  sessions.length = 0;
  connectFailure.error = null;
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(async () => {
  await settle(() => root.unmount());
  host.remove();
});

function inActivity(mode: "visible" | "hidden") {
  return (
    <Activity mode={mode}>
      <RemoteDesktop {...props} />
    </Activity>
  );
}

describe("lifecycle", () => {
  test("StrictMode leaves exactly one session open, bound to the rendered elements", async () => {
    await render(<RemoteDesktop {...props} />);
    const session = onlySession();
    expect(sessions).toHaveLength(1);
    expect(session.options.video).toBe(host.querySelector("video") as HTMLVideoElement);
    expect(session.options.input).toBe(surface());
  });

  test("hiding it in an Activity closes the session and showing it opens one", async () => {
    await render(inActivity("visible"));
    await render(inActivity("hidden"));
    expect(openSessions()).toEqual([]);
    await render(inActivity("visible"));
    expect(onlySession().options.input).toBe(surface());
  });

  test("unmounting closes every session and removes its listeners", async () => {
    await render(<RemoteDesktop {...props} />);
    await render(null);
    expect(openSessions()).toEqual([]);
    expect(sessions.map((session) => session.listenerCount)).toEqual(sessions.map(() => 0));
  });

  test("mounting and unmounting in one tick leaves nothing open", async () => {
    await settle(() => {
      root.render(<RemoteDesktop {...props} />);
      root.render(null);
    });
    expect(openSessions()).toEqual([]);
  });

  test("new inline callbacks, routes and settings objects do not reconnect", async () => {
    const seen: string[] = [];
    const view = (tag: string) => (
      <RemoteDesktop
        {...props}
        serverUrl={new URL("https://desk.example.com")}
        routes={["direct"]}
        settings={{ maxKbps: 8000 }}
        getGrant={() => Promise.resolve(tag)}
        onStateChange={(state) => seen.push(`${tag}:${state.status}`)}
      />
    );
    await render(view("first"));
    const session = onlySession();
    const opened = sessions.length;
    await render(view("second"));
    expect(sessions.length).toBe(opened);
    expect(onlySession()).toBe(session);
    await settle(() => session.emit("state", { status: "connecting", route: "direct" }));
    expect(seen.at(-1)).toBe("second:connecting");
    expect(await session.options.getGrant({ viewerKey: "v" })).toBe("second");
  });

  test("another machine replaces the session", async () => {
    await render(<RemoteDesktop {...props} />);
    const first = onlySession();
    await render(<RemoteDesktop {...props} machineId="machine-0000000002" />);
    expect(first.closed).toBe(true);
    expect(onlySession().options.machineId).toBe("machine-0000000002");
  });

  test("reconnect on the handle opens a fresh session", async () => {
    const handle = createRef<RemoteDesktopHandle>();
    await render(<RemoteDesktop {...props} ref={handle} />);
    const first = onlySession();
    await settle(() => handle.current?.reconnect());
    expect(first.closed).toBe(true);
    expect(onlySession()).not.toBe(first);
  });
});

describe("sound", () => {
  test("is switched through the handle, also while only viewing, and reported", async () => {
    const handle = createRef<RemoteDesktopHandle>();
    const seen: unknown[] = [];
    await render(
      <RemoteDesktop
        {...props}
        ref={handle}
        viewOnly
        onSoundChange={(sound) => seen.push(sound)}
      />,
    );
    await settle(() => onlySession().emit("sound", { available: true, muted: true }));
    await settle(() => handle.current?.setMuted(false));
    expect(onlySession().sound).toEqual({ available: true, muted: false });
    expect(seen.slice(-3)).toEqual([
      { available: false, muted: true },
      { available: true, muted: true },
      { available: true, muted: false },
    ]);
  });
});

describe("phone keyboard", () => {
  test("is opened through the handle and reported to the callback", async () => {
    const handle = createRef<RemoteDesktopHandle>();
    const seen: unknown[] = [];
    await render(
      <RemoteDesktop {...props} ref={handle} onKeyboardChange={(state) => seen.push(state)} />,
    );
    await settle(() => {
      handle.current?.openKeyboard();
      handle.current?.pressKey("Tab");
      handle.current?.toggleModifier("MetaLeft");
    });
    expect(onlySession().pressedKeys).toEqual(["Tab"]);
    expect(seen).toEqual([
      { open: true, modifiers: [] },
      { open: true, modifiers: ["MetaLeft"] },
    ]);
  });

  test("closes for view only and stays closed", async () => {
    const handle = createRef<RemoteDesktopHandle>();
    await render(<RemoteDesktop {...props} ref={handle} />);
    await settle(() => handle.current?.openKeyboard());
    await render(<RemoteDesktop {...props} ref={handle} viewOnly />);
    expect(onlySession().keyboard.open).toBe(false);
    await settle(() => {
      handle.current?.openKeyboard();
      handle.current?.pressKey("Tab");
    });
    expect(onlySession().keyboard.open).toBe(false);
    expect(onlySession().pressedKeys).toEqual([]);
  });
});

describe("gamepad", () => {
  test("is off by default, follows the prop and survives a reconnect", async () => {
    const handle = createRef<RemoteDesktopHandle>();
    await render(<RemoteDesktop {...props} ref={handle} />);
    const first = onlySession();
    expect(first.gamepad).toBeNull();
    await render(<RemoteDesktop {...props} ref={handle} gamepad="xbox" />);
    expect(first.gamepad).toBe("xbox");
    await settle(() => handle.current?.reconnect());
    expect(onlySession()).not.toBe(first);
    expect(onlySession().gamepad).toBe("xbox");
    await render(<RemoteDesktop {...props} ref={handle} gamepad={null} />);
    expect(onlySession().gamepad).toBeNull();
  });

  test("is off while viewing only, and reports reach the callback", async () => {
    const seen: unknown[] = [];
    const view = (viewOnly: boolean) => (
      <RemoteDesktop
        {...props}
        gamepad="keyboard"
        viewOnly={viewOnly}
        onGamepadChange={(report) => seen.push(report)}
      />
    );
    await render(view(true));
    expect(onlySession().gamepad).toBeNull();
    await render(view(false));
    expect(onlySession().gamepad).toBe("keyboard");
    const report = { mode: "keyboard", controller: "missing", host: "ready" };
    await settle(() => onlySession().emit("gamepad", report));
    expect(seen).toEqual([report]);
  });
});

describe("forwarding", () => {
  test("state, stats, notices and errors reach the callbacks", async () => {
    const received: unknown[] = [];
    await render(
      <RemoteDesktop
        {...props}
        onStateChange={(state) => received.push(state.status)}
        onStats={(stats) => received.push(stats.fps)}
        onNotice={(code) => received.push(code)}
        onError={(error) => received.push(error.code)}
      />,
    );
    received.length = 0;
    const session = onlySession();
    await settle(() => {
      session.emit("state", {
        status: "connected",
        route: "direct",
        relayed: false,
        canControl: true,
      });
      session.emit("stats", { fps: 60 });
      session.emit("notice", { code: "input-permission-missing" });
      session.emit("error", new OpenDeskError("playback-blocked", "blocked"));
    });
    expect(received).toEqual(["connected", 60, "input-permission-missing", "playback-blocked"]);
    expect(host.querySelector('[role="status"]')?.textContent).toBe("Connected");
  });

  test("a connect that throws is reported as an error instead of crashing", async () => {
    const codes: string[] = [];
    connectFailure.error = new OpenDeskError("invalid-options", "bad machine id");
    await render(<RemoteDesktop {...props} onError={(error) => codes.push(error.code)} />);
    expect(codes).toContain("invalid-options");
    expect(host.querySelector('[role="status"]')?.textContent).toBe("Disconnected");
  });
});

describe("a connect that throws", () => {
  for (const [code, reason] of [
    ["insecure-context", "unsupported-browser"],
    ["invalid-options", "internal"],
  ] as const) {
    test(`closes as ${reason} after ${code}`, async () => {
      const states: SessionState[] = [];
      connectFailure.error = new OpenDeskError(code, "refused");
      await render(<RemoteDesktop {...props} onStateChange={(state) => states.push(state)} />);
      expect(states.at(-1)).toEqual({ status: "closed", reason });
    });
  }
});

describe("live options", () => {
  test("new stream settings update the running session, and leaving them out resets them", async () => {
    await render(<RemoteDesktop {...props} settings={{ maxKbps: 8000, maxFps: 60 }} />);
    const session = onlySession();
    const chosen = { maxWidth: 1280, maxHeight: 720, maxFps: 30, maxKbps: 2000, keepSize: true };
    await render(<RemoteDesktop {...props} settings={chosen} />);
    expect(session.settingsUpdates.at(-1)).toEqual(chosen);
    await render(<RemoteDesktop {...props} />);
    expect(session.settingsUpdates.at(-1)).toEqual(DEFAULT_SETTINGS);
    expect(onlySession()).toBe(session);
  });

  test("view only blocks the input surface without reconnecting", async () => {
    await render(<RemoteDesktop {...props} />);
    const session = onlySession();
    focusSurfaceAsTheSdkAllows();
    await render(<RemoteDesktop {...props} viewOnly />);
    expect(surface().hasAttribute("inert")).toBe(true);
    expect(document.activeElement).not.toBe(surface());
    await render(<RemoteDesktop {...props} />);
    expect(surface().hasAttribute("inert")).toBe(false);
    expect(onlySession()).toBe(session);
  });
});

describe("keyboard", () => {
  test("the release shortcut also leaves the field of the on-screen keyboard", async () => {
    await render(<RemoteDesktop {...props} />);
    const field = document.createElement("textarea");
    surface().append(field);
    field.focus();
    expect(document.activeElement).toBe(field);
    field.dispatchEvent(
      new KeyboardEvent("keydown", {
        code: "KeyM",
        ctrlKey: true,
        altKey: true,
        shiftKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    expect(document.activeElement).toBe(document.body);
  });

  test("the release shortcut moves focus out and never reaches the remote", async () => {
    let released = 0;
    await render(<RemoteDesktop {...props} onKeyboardRelease={() => released++} />);
    const forwarded: string[] = [];
    surface().addEventListener("keydown", (event) => forwarded.push(event.code));
    focusSurfaceAsTheSdkAllows();
    const press = (code: string, modifiers: boolean) =>
      surface().dispatchEvent(
        new KeyboardEvent("keydown", {
          code,
          ctrlKey: modifiers,
          altKey: modifiers,
          shiftKey: modifiers,
          bubbles: true,
          cancelable: true,
        }),
      );
    press("KeyM", false);
    press("KeyM", true);
    expect(forwarded).toEqual(["KeyM"]);
    expect(released).toBe(1);
    expect(document.activeElement).not.toBe(surface());
  });
});
