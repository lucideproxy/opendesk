import type { SessionStats } from "@opendesk/react";
import { DotBars } from "@opendesk/ui";
import type { ReactNode } from "react";
import { ROUTE_NAMES } from "../../lib/routes.ts";

const PENDING = "Measuring";
const UNAVAILABLE = "Unavailable";
const LARGE_UNITS = ["kB", "MB", "GB", "TB"];

function milliseconds(value: number | null): string {
  if (value === null) return PENDING;
  return `${value < 10 ? value.toFixed(1) : Math.round(value)} ms`;
}

function bitrate(kbps: number): string {
  return kbps >= 1000 ? `${(kbps / 1000).toFixed(1)} Mbps` : `${Math.round(kbps)} kbps`;
}

function dataSize(bytes: number): string {
  let value = bytes;
  let unit = "B";
  for (const larger of LARGE_UNITS) {
    if (Math.round(value) < 1000) break;
    value /= 1000;
    unit = larger;
  }
  return `${value.toFixed(unit === "B" || value >= 100 ? 0 : 1)} ${unit}`;
}

function dataTotal(bytes: number | undefined): ReactNode {
  if (bytes === undefined) return UNAVAILABLE;
  const exact = `${bytes.toLocaleString("en")} ${bytes === 1 ? "byte" : "bytes"}`;
  if (bytes < 1000) return exact;
  return (
    <>
      <span className="block">{dataSize(bytes)}</span>{" "}
      <span className="block text-muted-foreground">{exact}</span>
    </>
  );
}

function rows(stats: SessionStats): [string, ReactNode][] {
  const values: [string, ReactNode][] = [
    ["Route", ROUTE_NAMES[stats.route]],
    ["Path", stats.relayed ? "Relayed" : "Direct"],
    ["Round trip", milliseconds(stats.roundTripMs)],
  ];
  if (typeof stats.sentFps === "number")
    values.push(["Host output", `${Math.round(stats.sentFps)} fps`]);
  values.push(["Frame rate", `${Math.round(stats.fps)} fps`]);
  if (typeof stats.renderedFps === "number")
    values.push(["Rendered", `${Math.round(stats.renderedFps)} fps`]);
  if (typeof stats.frameDropRate === "number")
    values.push(["Frame drops", `${(stats.frameDropRate * 100).toFixed(1)}%`]);
  values.push(
    ["Bitrate", bitrate(stats.kbps)],
    ["Data received", dataTotal(stats.dataUsage?.receivedBytes)],
    ["Data sent", dataTotal(stats.dataUsage?.sentBytes)],
    ["Lost packets", String(stats.packetsLost)],
  );
  if (typeof stats.packetLossRate === "number")
    values.push(["Recent loss", `${(stats.packetLossRate * 100).toFixed(1)}%`]);
  values.push(
    ["Resolution", `${stats.width} × ${stats.height}`],
    ["Buffer", milliseconds(stats.jitterBufferMs)],
    ["Encode", milliseconds(stats.encodeMs)],
    ["Decode", milliseconds(stats.decodeMs)],
  );
  return values;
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
                <dd className="text-right tabular-nums">{value}</dd>
              </div>
            ))}
          </dl>
          <p className="text-muted-foreground">
            Data is counted by this browser. Relay providers count and bill their own traffic.
          </p>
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
