export const ROUTES = ["direct", "cloudflare", "coturn"] as const;
export type Route = (typeof ROUTES)[number];

export type Phase =
  | { kind: "trying"; route: Route; waiting: readonly Route[] }
  | { kind: "connected"; route: Route }
  | { kind: "failed" };

export type Attempts = {
  working: Readonly<Record<Route, boolean>>;
  lastWorked: Route | null;
  unanswered: readonly Route[];
  phase: Phase;
};

export type Action = { type: "set-working"; route: Route; working: boolean } | { type: "settle" };

export const INITIAL: Attempts = {
  working: { direct: true, cloudflare: true, coturn: true },
  lastWorked: "direct",
  unanswered: [],
  phase: { kind: "connected", route: "direct" },
};

function start(attempts: Attempts): Attempts {
  const { lastWorked } = attempts;
  const queue = ROUTES.toSorted((a, b) => Number(b === lastWorked) - Number(a === lastWorked));
  return next({ ...attempts, unanswered: [] }, queue);
}

function next(attempts: Attempts, queue: readonly Route[]): Attempts {
  const [route, ...waiting] = queue;
  return { ...attempts, phase: route ? { kind: "trying", route, waiting } : { kind: "failed" } };
}

function settle(attempts: Attempts): Attempts {
  const { phase, working } = attempts;
  if (phase.kind !== "trying") return attempts;
  const { route, waiting } = phase;
  if (working[route]) {
    return { ...attempts, lastWorked: route, phase: { kind: "connected", route } };
  }
  return next({ ...attempts, unanswered: [...attempts.unanswered, route] }, waiting);
}

function setWorking(attempts: Attempts, route: Route, working: boolean): Attempts {
  const changed = { ...attempts, working: { ...attempts.working, [route]: working } };
  const { phase } = attempts;
  if (working) {
    if (phase.kind === "failed") return start(changed);
    if (!attempts.unanswered.includes(route)) return changed;
    const unanswered = attempts.unanswered.filter((name) => name !== route);
    if (phase.kind !== "trying") return { ...changed, unanswered };
    return { ...changed, unanswered, phase: { ...phase, waiting: [...phase.waiting, route] } };
  }
  return phase.kind === "connected" && phase.route === route ? start(changed) : changed;
}

export function reduce(attempts: Attempts, action: Action): Attempts {
  switch (action.type) {
    case "settle":
      return settle(attempts);
    case "set-working":
      return setWorking(attempts, action.route, action.working);
  }
}

export type LaneState = "connected" | "trying" | "unanswered" | "off" | "ready";

export function laneState({ phase, unanswered, working }: Attempts, route: Route): LaneState {
  if (phase.kind === "connected" && phase.route === route) return "connected";
  if (phase.kind === "trying" && phase.route === route) return "trying";
  if (unanswered.includes(route)) return "unanswered";
  return working[route] ? "ready" : "off";
}
