import type { DidideskError } from "../../../src/errors.ts";
import type { ConnectOptions } from "../../../src/session/options.ts";
import type { SessionState } from "../../../src/session/state.ts";
import { ViewerSession } from "../../../src/session/viewer-session.ts";
import type { SessionStats } from "../../../src/stats/stats-monitor.ts";
import type { Timing } from "../../../src/timing.ts";
import { FakeHost, MACHINE_ID } from "./fake-host.ts";
import { FakePeerConnection } from "./fake-peer.ts";
import { FakeSocket } from "./fake-socket.ts";
import { defineValue, openPage, type Page } from "./page.ts";
import { until } from "./until.ts";

const FAST: Timing = {
  readyTimeoutMs: 200,
  grantTimeoutMs: 200,
  pingIntervalMs: 1000,
  disconnectGraceMs: 20,
  endReasonGraceMs: 20,
  statsIntervalMs: 10,
  stableAfterMs: 60_000,
  retryDelaysMs: [1, 1, 1],
};

const H264_CODECS = [
  { mimeType: "video/VP8" },
  {
    mimeType: "video/H264",
    sdpFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=64001f",
  },
  {
    mimeType: "video/H264",
    sdpFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
  },
];

export function useCodecs(codecs: object[]): void {
  defineValue(globalThis, "RTCRtpReceiver", { getCapabilities: () => ({ codecs }) });
}

export type Stage = { host: FakeHost; page: Page; view: (options?: ViewOptions) => Viewer };
export type ViewOptions = Partial<ConnectOptions> & { timing?: Partial<Timing> };

export class Viewer {
  readonly states: SessionState[] = [];
  readonly errors: DidideskError[] = [];
  readonly stats: SessionStats[] = [];

  constructor(readonly session: ViewerSession) {
    session.on("state", (state) => this.states.push(state));
    session.on("error", (error) => this.errors.push(error));
    session.on("stats", (stats) => this.stats.push(stats));
  }

  async reaches<Status extends SessionState["status"]>(
    status: Status,
  ): Promise<Extract<SessionState, { status: Status }>> {
    const isWanted = (state: SessionState): state is Extract<SessionState, { status: Status }> =>
      state.status === status;
    return until(
      () => {
        const { state } = this.session;
        return isWanted(state) ? state : null;
      },
      `the ${status} state, last was ${JSON.stringify(this.session.state)}`,
    );
  }
}

export async function setStage(): Promise<Stage & { strike: () => void }> {
  const page = openPage();
  const originalSocket = globalThis.WebSocket;
  defineValue(globalThis, "WebSocket", FakeSocket);
  defineValue(globalThis, "RTCPeerConnection", FakePeerConnection);
  useCodecs(H264_CODECS);
  const host = await FakeHost.start();
  const viewers: Viewer[] = [];
  const view = ({ timing, ...options }: ViewOptions = {}): Viewer => {
    const session = new ViewerSession(
      {
        serverUrl: "https://desk.example.com",
        machineId: MACHINE_ID,
        hostKey: host.key.publicKey,
        getGrant: host.getGrant,
        video: page.video,
        input: page.surface,
        ...options,
      },
      { ...FAST, ...timing },
    );
    const viewer = new Viewer(session);
    viewers.push(viewer);
    return viewer;
  };
  const strike = () => {
    for (const { session } of viewers) session.close();
    page.restore();
    defineValue(globalThis, "WebSocket", originalSocket);
  };
  return { host, page, view, strike };
}
