import { decodePointer } from "@dididesk/protocol";
import type { Reception } from "../probe/losses.ts";

export type CandidateEnd = {
  type: string;
  address: string;
  port: number;
  url: string | null;
};

export type SelectedPair = { local: CandidateEnd; remote: CandidateEnd };

export type RtcTap = {
  selectedPair(): Promise<SelectedPair | null>;
  send(label: "control" | "pointer", data: string | number[]): boolean;
  reception(): Promise<Reception>;
  armEcho(target: string): void;
  echo(): Promise<number>;
};

declare global {
  interface Window {
    didideskRtc: RtcTap;
  }
}

const peers: RTCPeerConnection[] = [];
const channels = new Map<string, RTCDataChannel>();
const hostFrameRates: number[] = [];

function collectStats({ data }: MessageEvent<unknown>): void {
  if (typeof data !== "string") return;
  const message = JSON.parse(data) as { type: string; fps: number };
  if (message.type === "stats") hostFrameRates.push(message.fps);
}

function connectedPeer(): RTCPeerConnection | undefined {
  return peers.findLast((candidate) => candidate.connectionState === "connected");
}

window.RTCPeerConnection = class extends RTCPeerConnection {
  constructor(configuration?: RTCConfiguration) {
    super(configuration);
    peers.push(this);
    this.addEventListener("datachannel", ({ channel }) => {
      channels.set(channel.label, channel);
      if (channel.label === "control") channel.addEventListener("message", collectStats);
    });
  }
};

type Transport = { type: string; selectedCandidatePairId?: string };
type CandidatePair = { localCandidateId: string; remoteCandidateId: string };
type Candidate = { candidateType: string; address?: string; port: number; url?: string };
type InboundVideo = {
  type: string;
  kind?: string;
  framesReceived?: number;
  framesDecoded?: number;
  packetsLost?: number;
};

function describe(stats: RTCStatsReport, id: string): CandidateEnd {
  const candidate = stats.get(id) as Candidate;
  return {
    type: candidate.candidateType,
    address: candidate.address ?? "",
    port: candidate.port,
    url: candidate.url ?? null,
  };
}

const SAME_PLACE = 0.001;

function timeEcho(channel: RTCDataChannel, target: Element): Promise<number> {
  return new Promise((resolve) => {
    const onMove = (moved: PointerEvent) => {
      const box = target.getBoundingClientRect();
      const x = (moved.clientX - box.left) / box.width;
      const y = (moved.clientY - box.top) / box.height;
      const listening = new AbortController();
      const onPacket = ({ data }: MessageEvent<ArrayBuffer>) => {
        const packet = decodePointer(new Uint8Array(data));
        if (packet?.kind !== "absolute") return;
        const offset = Math.max(Math.abs(packet.x / 0xffff - x), Math.abs(packet.y / 0xffff - y));
        if (offset > SAME_PLACE) return;
        listening.abort();
        resolve(performance.now() - moved.timeStamp);
      };
      channel.addEventListener("message", onPacket, { signal: listening.signal });
    };
    addEventListener("pointermove", onMove, { capture: true, once: true });
  });
}

let echo: Promise<number> | null = null;

window.didideskRtc = {
  armEcho(target) {
    const channel = channels.get("pointer");
    const element = document.querySelector(target);
    if (!channel || !element) throw new Error("no pointer channel or target to time an echo on");
    echo = timeEcho(channel, element);
  },
  echo() {
    if (!echo) throw new Error("arm the echo before asking for it");
    return echo;
  },
  async reception() {
    const stats = await connectedPeer()?.getStats();
    for (const entry of (stats?.values() ?? []) as Iterable<InboundVideo>) {
      if (entry.type !== "inbound-rtp" || entry.kind !== "video") continue;
      return {
        received: entry.framesReceived ?? 0,
        decoded: entry.framesDecoded ?? 0,
        packetsLost: entry.packetsLost ?? 0,
        hostFrameRates: [...hostFrameRates],
      };
    }
    throw new Error("no inbound video to count frames on");
  },
  async selectedPair() {
    const peer = connectedPeer();
    if (!peer) return null;
    const stats = await peer.getStats();
    for (const entry of stats.values() as IterableIterator<Transport>) {
      if (entry.type !== "transport" || !entry.selectedCandidatePairId) continue;
      const pair = stats.get(entry.selectedCandidatePairId) as CandidatePair;
      return {
        local: describe(stats, pair.localCandidateId),
        remote: describe(stats, pair.remoteCandidateId),
      };
    }
    return null;
  },
  send(label, data) {
    const channel = channels.get(label);
    if (channel?.readyState !== "open") return false;
    if (typeof data === "string") channel.send(data);
    else channel.send(new Uint8Array(data));
    return true;
  },
};
