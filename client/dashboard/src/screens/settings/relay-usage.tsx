import type { RelayAllowance } from "@opendesk/protocol";
import { useCallback } from "react";
import { request } from "../../api/http.ts";
import { ErrorNotice } from "../../components/notice.tsx";
import { useResource } from "../../lib/use-resource.ts";
import { Section } from "./section.tsx";

function duration(seconds: number): string {
  const minutes = Math.floor(seconds / 60);
  const remaining = seconds % 60;
  if (!remaining) return `${minutes} min`;
  return minutes ? `${minutes} min ${remaining} s` : `${remaining} s`;
}

function resetTime(resetsAt: string): string {
  return new Date(resetsAt).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
    timeZone: "UTC",
    timeZoneName: "short",
  });
}

export function RelayUsage({ userId }: { userId: string }) {
  const load = useCallback(
    () => request<RelayAllowance>("GET", "/api/usage", { expectedUserId: userId }),
    [userId],
  );
  const { data, error } = useResource(load, 60_000);
  if (error)
    return (
      <Section title="Relay usage">
        <ErrorNotice message={error} />
      </Section>
    );
  if (!data || (data.limitSeconds === null && data.cloudflare === undefined)) return null;
  const { month, day, resetsAt, reservedSeconds, limitSeconds } = data;
  const label = new Date(`${day ?? `${month}-01`}T00:00:00Z`).toLocaleDateString(undefined, {
    ...(day !== undefined && { day: "numeric" }),
    month: "long",
    year: "numeric",
    timeZone: "UTC",
  });
  return (
    <Section title="Relay usage">
      {limitSeconds !== null ? (
        <>
          <div className="flex flex-wrap justify-between gap-2 text-sm">
            <span>{label} (UTC)</span>
            <span className="font-medium tabular-nums">
              {duration(reservedSeconds)} of {duration(limitSeconds)}
            </span>
          </div>
          <progress
            aria-label="Relay time used or reserved"
            className="h-2 w-full accent-primary"
            max={limitSeconds}
            value={Math.min(reservedSeconds, limitSeconds)}
          />
          {resetsAt !== undefined ? <p className="text-sm">Resets {resetTime(resetsAt)}</p> : null}
          <p className="text-muted-foreground text-sm">
            Includes time reserved for relay connections across your account and projects. Direct
            connections use no relay time.
          </p>
        </>
      ) : null}
      {data.cloudflare ? (
        <div className="grid gap-2 text-sm">
          <h3 className="font-medium">Cloudflare relay · last 24 hours</h3>
          <dl className="grid grid-cols-[1fr_auto] gap-x-4 tabular-nums">
            <dt>Incoming</dt>
            <dd>{data.cloudflare.ingressBytes.toLocaleString()} bytes</dd>
            <dt>Outgoing</dt>
            <dd>{data.cloudflare.egressBytes.toLocaleString()} bytes</dd>
          </dl>
          <p className="text-muted-foreground">
            Through {new Date(data.cloudflare.to).toLocaleString()}. Cloudflare may sample these
            totals. Direct connections and project grants are excluded.
          </p>
        </div>
      ) : data.cloudflare === null ? (
        <p className="text-muted-foreground text-sm">
          Cloudflare relay data is temporarily unavailable.
        </p>
      ) : null}
    </Section>
  );
}
