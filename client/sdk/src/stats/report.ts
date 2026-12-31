export type StreamTotals = {
  at: number;
  bytes: number;
  framesDecoded: number;
  decodeSeconds: number;
  bufferSeconds: number;
  framesEmitted: number;
  packetsLost: number;
  packetsReceived: number;
  framesDropped: number;
  fps: number | null;
  width: number;
  height: number;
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
    at: video.timestamp,
    bytes: numeric(video["bytesReceived"]),
    framesDecoded: numeric(video["framesDecoded"]),
    decodeSeconds: numeric(video["totalDecodeTime"]),
    bufferSeconds: numeric(video["jitterBufferDelay"]),
    framesEmitted: numeric(video["jitterBufferEmittedCount"]),
    packetsLost: numeric(video["packetsLost"]),
    packetsReceived: numeric(video["packetsReceived"]),
    framesDropped: numeric(video["framesDropped"]),
    fps: typeof video["framesPerSecond"] === "number" ? video["framesPerSecond"] : null,
    width: numeric(video["frameWidth"]),
    height: numeric(video["frameHeight"]),
  };
}

function selectedPair(all: ReportEntry[]): ReportEntry | undefined {
  const selectedId = all.find(({ type }) => type === "transport")?.["selectedCandidatePairId"];
  const pairs = all.filter(({ type }) => type === "candidate-pair");
  return (
    pairs.find(({ id }) => id === selectedId) ??
    pairs.find(({ selected, nominated, state }) => selected ?? (nominated && state === "succeeded"))
  );
}

export function isRelayed(report: RTCStatsReport): boolean {
  const all = entries(report);
  const pair = selectedPair(all);
  if (!pair) return false;
  const ends = [pair["localCandidateId"], pair["remoteCandidateId"]];
  return all.some(({ id, candidateType }) => ends.includes(id) && candidateType === "relay");
}
