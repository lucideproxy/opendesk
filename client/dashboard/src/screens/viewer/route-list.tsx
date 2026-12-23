import type { Route, SessionState } from "@dididesk/react";
import { Status, type StatusTone } from "../../components/status.tsx";
import { ROUTE_FAILURES, ROUTE_NAMES } from "../../lib/routes.ts";

export type RouteListProps = {
  state: SessionState;
  routes: readonly Route[];
  attempted: readonly Route[];
};

type Row = { route: Route; tone: StatusTone; word: string };

function rows({ state, routes, attempted }: RouteListProps): Row[] {
  if (state.status === "closed") {
    if (state.reason !== "routes-failed") return [];
    return state.triedRoutes.map(({ route, reason }) => ({
      route,
      tone: "bad",
      word: ROUTE_FAILURES[reason],
    }));
  }
  if (state.status === "connected") return [];
  return routes.map((route) => {
    if (route === state.route) return { route, tone: "busy", word: "Trying" };
    if (attempted.includes(route)) return { route, tone: "warn", word: "Didn't connect" };
    return { route, tone: "idle", word: "Waiting" };
  });
}

export function RouteList(props: RouteListProps) {
  const shown = rows(props);
  if (shown.length === 0) return null;
  return (
    <ul className="divide-y rounded-lg border" aria-label="Routes">
      {shown.map(({ route, tone, word }) => (
        <li key={route} className="flex flex-wrap items-center justify-between gap-x-4 px-3 py-2">
          <span>{ROUTE_NAMES[route]}</span>
          <Status tone={tone}>{word}</Status>
        </li>
      ))}
    </ul>
  );
}
