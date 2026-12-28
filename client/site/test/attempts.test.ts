import { describe, expect, test } from "bun:test";
import { type Action, type Attempts, INITIAL, laneState, reduce } from "../src/routes/attempts.ts";

function after(actions: Action[], from: Attempts = INITIAL): Attempts {
  return actions.reduce(reduce, from);
}

const SETTLE: Action = { type: "settle" };
const knockOut = (route: "cloudflare" | "coturn" | "direct"): Action => ({
  type: "set-working",
  route,
  working: false,
});

describe("route attempts", () => {
  test("a dropped route is tried again before the next one takes over", () => {
    const dropped = after([knockOut("direct")]);
    expect(dropped.phase).toMatchObject({ kind: "trying", route: "direct" });
    const next = after([SETTLE], dropped);
    expect(next.phase).toMatchObject({ kind: "trying", route: "cloudflare" });
    expect(laneState(next, "direct")).toBe("unanswered");
    expect(after([SETTLE], next).phase).toEqual({ kind: "connected", route: "cloudflare" });
  });

  test("the route that worked last is tried first", () => {
    const onRelay = after([knockOut("direct"), knockOut("cloudflare"), SETTLE, SETTLE, SETTLE]);
    expect(onRelay.phase).toEqual({ kind: "connected", route: "coturn" });
    const restored = after(
      [{ type: "set-working", route: "direct", working: true }, knockOut("coturn")],
      onRelay,
    );
    expect(restored.phase).toMatchObject({ kind: "trying", route: "coturn" });
    expect(after([SETTLE], restored).phase).toMatchObject({ route: "direct" });
  });

  test("a route that isn't in use can go without touching the connection", () => {
    const changed = after([knockOut("coturn")]);
    expect(changed.phase).toEqual({ kind: "connected", route: "direct" });
    expect(laneState(changed, "coturn")).toBe("off");
  });

  test("a route that returns after it failed is tried again", () => {
    const back = after([
      knockOut("direct"),
      SETTLE,
      knockOut("cloudflare"),
      knockOut("coturn"),
      { type: "set-working", route: "direct", working: true },
    ]);
    expect(back.phase).toMatchObject({ kind: "trying", route: "cloudflare" });
    const settled = after([SETTLE, SETTLE, SETTLE], back);
    expect(settled.phase).toEqual({ kind: "connected", route: "direct" });
  });

  test("fails when nothing answers and starts over when a route returns", () => {
    const failed = after([
      knockOut("direct"),
      knockOut("cloudflare"),
      knockOut("coturn"),
      SETTLE,
      SETTLE,
      SETTLE,
    ]);
    expect(failed.phase).toEqual({ kind: "failed" });
    const back = after([{ type: "set-working", route: "cloudflare", working: true }], failed);
    expect(after([SETTLE, SETTLE], back).phase).toEqual({ kind: "connected", route: "cloudflare" });
  });
});
