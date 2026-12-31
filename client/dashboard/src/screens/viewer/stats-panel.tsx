import type { SessionStats } from "@opendesk/react";
import { DotBars } from "@opendesk/ui";
import { ROUTE_NAMES } from "../../lib/routes.ts";

const PENDING = "Measuring";

function milliseconds(value: number | null): string {
  if (value === null) return PENDING;
  return `${value < 10 ? value.toFixed(1) : Math.round(value)} ms`;
}

function bitrate(kbps: number): string {
  return kbps >= 1000 ? `${(kbps / 1000).toFixed(1)} Mbps` : `${Math.round(kbps)} kbps`;
}

function rows(stats: SessionStats): [string, string][] {
  return [
    ["Route", ROUTE_NAMES[stats.route]],
    ["Path", stats.relayed ? "Relayed" : "Direct"],
    ["Round trip", milliseconds(stats.roundTripMs)],
    ...(typeof stats.sentFps !== "number"
      ? []
      : [["Host output", `${Math.round(stats.sentFps)} fps`] as [string, string]]),
    ["Frame rate", `${Math.round(stats.fps)} fps`],
    ["Bitrate", bitrate(stats.kbps)],
    ["Lost packets", String(stats.packetsLost)],
    ["Resolution", `${stats.width} × ${stats.height}`],
    ["Buffer", milliseconds(stats.jitterBufferMs)],
    ["Encode", milliseconds(stats.encodeMs)],
    ["Decode", milliseconds(stats.decodeMs)],
  ];
}

type HistoryProps = { label: string; values: readonly number[]; format: (value: number) => string };

function History({ label, values, format }: HistoryProps) {
  return (
    <div className="grid gap-1.5">
      <p className="text-muted-foreground">{label}</p>
      <DotBars values={values} label={label} formatValue={format} className="history" />
    </div>
  );
}

export function StatsPanel({ samples }: { samples: readonly SessionStats[] }) {
  const stats = samples.at(-1);
  const latencies = samples.flatMap(({ roundTripMs }) =>
    roundTripMs === null ? [] : [roundTripMs],
  );

  return (
    <aside
      aria-label="Connection statistics"
      className="absolute right-3 bottom-3 z-20 pointer-coarse:bottom-18 grid max-h-[calc(100%-5.5rem)] w-64 max-w-[calc(100%-1.5rem)] gap-3 overflow-y-auto rounded-xl border bg-popover p-4 text-xs"
    >
      {stats ? (
        <>
          <dl className="grid gap-1">
            {rows(stats).map(([term, value]) => (
              <div key={term} className="flex justify-between gap-3">
                <dt className="text-muted-foreground">{term}</dt>
                <dd className="tabular-nums">{value}</dd>
              </div>
            ))}
          </dl>
          <History label="Round trip over time" values={latencies} format={milliseconds} />
          <History
            label="Bitrate over time"
            values={samples.map(({ kbps }) => kbps)}
            format={bitrate}
          />
        </>
      ) : (
        <p>Measuring the connection</p>
      )}
    </aside>
  );
}
