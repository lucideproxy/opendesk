import { Status, type StatusTone, Switch } from "@dididesk/ui";
import { AppWindow, LockKeyhole, Monitor } from "lucide-react";
import { useEffect, useReducer } from "react";
import { Card } from "../components/card.tsx";
import {
  type Attempts,
  INITIAL,
  type LaneState,
  laneState,
  reduce,
  type Route,
  ROUTES,
} from "./attempts.ts";

const ANSWER_MS = 700;
const TIMEOUT_MS = 1500;

const ROUTE_NAMES: Record<Route, { label: string; phrase: string }> = {
  cloudflare: { label: "Cloudflare", phrase: "Cloudflare" },
  coturn: { label: "Your own relay", phrase: "your own relay" },
  direct: { label: "Direct", phrase: "a direct connection" },
};

const LANE_STATUS: Record<LaneState, { tone: StatusTone; word: string }> = {
  connected: { tone: "ok", word: "Connected" },
  trying: { tone: "busy", word: "Trying" },
  unanswered: { tone: "bad", word: "No answer" },
  off: { tone: "idle", word: "Blocked" },
  ready: { tone: "idle", word: "Ready" },
};

function summary({ phase }: Attempts): string {
  switch (phase.kind) {
    case "connected":
      return `Connected through ${ROUTE_NAMES[phase.route].phrase}`;
    case "trying":
      return `Trying ${ROUTE_NAMES[phase.route].phrase}`;
    case "failed":
      return "Every route is blocked";
  }
}

export function RouteDemo() {
  const [attempts, dispatch] = useReducer(reduce, INITIAL);
  const { phase, working } = attempts;
  const tryingRoute = phase.kind === "trying" ? phase.route : null;
  const answers = tryingRoute !== null && working[tryingRoute];

  useEffect(() => {
    if (tryingRoute === null) return;
    const timer = setTimeout(() => dispatch({ type: "settle" }), answers ? ANSWER_MS : TIMEOUT_MS);
    return () => clearTimeout(timer);
  }, [tryingRoute, answers]);

  return (
    <Card
      id="routes"
      title="If a route is blocked, it takes the next"
      line={<span role="status">{summary(attempts)}</span>}
    >
      <div className="route-map" data-phase={phase.kind}>
        <div className="route-end">
          <AppWindow aria-hidden="true" />
          Browser
        </div>
        <ul className="lanes">
          {ROUTES.map((route) => {
            const state = laneState(attempts, route);
            const { tone, word } = LANE_STATUS[state];
            return (
              <li key={route} className="lane" data-state={state} data-working={working[route]}>
                <span className="lane-track" aria-hidden="true" />
                <Switch
                  className="lane-stop"
                  label={ROUTE_NAMES[route].label}
                  description={<Status tone={tone}>{word}</Status>}
                  checked={working[route]}
                  onCheckedChange={(next) =>
                    dispatch({ type: "set-working", route, working: next })
                  }
                />
                <span className="lane-track" aria-hidden="true" />
              </li>
            );
          })}
        </ul>
        <div className="route-end">
          <Monitor aria-hidden="true" />
          Mac
        </div>
      </div>
      <p className="route-lock">
        <LockKeyhole aria-hidden="true" />
        End-to-end encrypted, even through a relay
      </p>
    </Card>
  );
}
