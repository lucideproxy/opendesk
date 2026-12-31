export type StreamTotals = {
  id: string;
  at: number;
  bytes: number;
  framesDecoded: number;
  framesRendered: number | null;
  decodeSeconds: number;
  bufferSeconds: number;
  framesEmitted: number;
  packetsLost: number;
  packetsReceived: number;
  framesDropped: number | null;
  fps: number | null;
  width: number;
  height: number;
};

export type DataSource = "transport" | "candidate-pair";

export type DataCounters = {
  id: string;
  at: number;
  receivedBytes: number;
  sentBytes: number;
};

type ReportEntry = RTCStats & Record<string, unknown>;

function entries(report: RTCStatsReport): ReportEntry[] {
  const found: ReportEntry[] = [];
  report.forEach((entry: ReportEntry) => found.push(entry));
  return found;
}

function numeric(value: unknown): number {
  return typeof value === "number" ? value : 0;
}

export function readTotals(report: RTCStatsReport): StreamTotals | null {
  const video = entries(report).find(
    ({ type, kind }) => type === "inbound-rtp" && kind === "video",
  );
  if (!video) return null;
  return {
    id: video.id,
    at: video.timestamp,
    bytes: numeric(video["bytesReceived"]),
    framesDecoded: numeric(video["framesDecoded"]),
    decodeSeconds: numeric(video["totalDecodeTime"]),
    bufferSeconds: numeric(video["jitterBufferDelay"]),
    framesEmitted: numeric(video["jitterBufferEmittedCount"]),
    packetsLost: numeric(video["packetsLost"]),
    packetsReceived: numeric(video["packetsReceived"]),
    framesDropped: typeof video["framesDropped"] === "number" ? video["framesDropped"] : null,
    framesRendered: typeof video["framesRendered"] === "number" ? video["framesRendered"] : null,
    fps: typeof video["framesPerSecond"] === "number" ? video["framesPerSecond"] : null,
    width: numeric(video["frameWidth"]),
    height: numeric(video["frameHeight"]),
  };
}

export function readCounters(report: RTCStatsReport, source: DataSource): DataCounters[] {
  return entries(report).flatMap(({ id, type, timestamp, bytesReceived, bytesSent }) =>
    type === source && typeof bytesReceived === "number" && typeof bytesSent === "number"
      ? [{ id, at: timestamp, receivedBytes: bytesReceived, sentBytes: bytesSent }]
      : [],
  );
}

function selectedPair(all: ReportEntry[]): ReportEntry | undefined {
  const selectedId = all.find(
    ({ type, selectedCandidatePairId }) =>
      type === "transport" && typeof selectedCandidatePairId === "string",
  )?.["selectedCandidatePairId"];
  const pairs = all.filter(({ type }) => type === "candidate-pair");
  return (
    pairs.find(({ id }) => id === selectedId) ??
    pairs.find(({ selected }) => selected === true) ??
    pairs.find(
      ({ selected, nominated, state }) => selected !== false && nominated && state === "succeeded",
    )
  );
}

function usesTurn({ candidateType, relayProtocol, url }: ReportEntry): boolean {
  if (candidateType === "relay") return true;
  if (candidateType !== "prflx") return false;
  return (
    (typeof relayProtocol === "string" && relayProtocol.length > 0) ||
    (typeof url === "string" && /^turns?:/i.test(url))
  );
}

export function isRelayed(report: RTCStatsReport): boolean {
  const all = entries(report);
  const pair = selectedPair(all);
  if (!pair) return false;
  const ends = [pair["localCandidateId"], pair["remoteCandidateId"]];
  return all.some((entry) => ends.includes(entry.id) && usesTurn(entry));
}
