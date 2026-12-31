import {
  randomChallenge,
  signDescription,
  type SigningKey,
  verifyDescription,
} from "@opendesk/grants";
import {
  type Candidate,
  type ControlFromHost,
  type EndCode,
  type FromHost,
  type IceServer,
  isRelayRoute,
  type PointerPacket,
  type Route,
  type ServerErrorCode,
  type ToViewer,
  type VideoRequest,
} from "@opendesk/protocol";
import { OpenDeskError, RouteError } from "../errors.ts";
import { withStereoSound } from "../media/stereo-sound.ts";
import { isAddressedTo } from "../signaling/addressing.ts";
import type { Signaling } from "../signaling/signaling.ts";
import type { ConnectionMeter, DataMeter } from "../stats/data-meter.ts";
import { Channels } from "./channels.ts";

type Offer = Extract<FromHost, { type: "session.offer" }>;
type Ice = Extract<ToViewer, { type: "session.ice" }>;

export type PeerHandlers = {
  channelOpened: (channels: Channels) => void;
  control: (message: ControlFromHost) => void;
  pointer: (packet: PointerPacket) => void;
};

export type PeerOptions = {
  signaling: Signaling;
  machineId: string;
  hostKey: string;
  sessionId: string;
  sessionKey: SigningKey;
  attempt: number;
  route: Route;
  grant: string;
  video: VideoRequest;
  routeTimeoutMs: number;
  disconnectGraceMs: number;
  endReasonGraceMs: number;
  meter: DataMeter;
  handlers: PeerHandlers;
};

function toRtcServer(server: IceServer): RTCIceServer {
  const { urls, username, credential } = server;
  return {
    urls,
    ...(username === undefined ? {} : { username }),
    ...(credential === undefined ? {} : { credential }),
  };
}

function toRtcCandidate(candidate: Candidate): RTCIceCandidateInit {
  return {
    candidate: candidate.candidate,
    sdpMid: candidate.sdpMid ?? null,
    sdpMLineIndex: candidate.sdpMLineIndex ?? null,
    usernameFragment: candidate.usernameFragment ?? null,
  };
}

export class Peer {
  readonly channels: Channels;
  private readonly lifetime = new AbortController();
  private readonly challenge = randomChallenge();
  private readonly created = Promise.withResolvers<RTCPeerConnection>();
  private readonly established = Promise.withResolvers<undefined>();
  private readonly ending = Promise.withResolvers<Error>();
  private readonly usage: ConnectionMeter;
  private readonly unsubscribe: () => void;
  private readonly routeTimer: ReturnType<typeof setTimeout>;
  private dropTimer: ReturnType<typeof setTimeout> | undefined;
  private controlTimer: ReturnType<typeof setTimeout> | undefined;
  private controlOpen = false;
  private transportLost = false;
  private interruptedAt: number | undefined;
  private connection: RTCPeerConnection | null = null;
  private videoReceiver: RTCRtpReceiver | null = null;
  private soundTrack: MediaStreamTrack | null = null;
  private isConnected = false;
  private hasOffer = false;
  private hasAnswered = false;
  private hasRemoteDescription = false;
  private candidateError: DOMException | undefined;
  private readonly remoteCandidates: (Candidate | null)[] = [];
  private readonly localCandidates: (Candidate | null)[] = [];

  constructor(private readonly options: PeerOptions) {
    const { signaling, sessionId, attempt, route, grant, video, handlers } = options;
    this.usage = options.meter.startConnection();
    this.channels = new Channels(
      {
        opened: (channels) => {
          this.controlOpen = true;
          handlers.channelOpened(channels);
          this.establish();
        },
        message: handlers.control,
        pointer: handlers.pointer,
        closed: () => {
          this.controlOpen = false;
          this.interruptedAt ??= Date.now();
          this.controlTimer ??= setTimeout(() => this.lose(), options.endReasonGraceMs);
        },
      },
      this.lifetime.signal,
    );
    this.unsubscribe = signaling.subscribe({
      message: (message) => this.receive(message),
      closed: (error) => this.loseSignaling(error),
    });
    this.routeTimer = setTimeout(
      () => this.fail(new RouteError("timeout", this.candidateError)),
      options.routeTimeoutMs,
    );
    signaling.send({
      type: "session.request",
      sessionId,
      attempt,
      route,
      grant,
      challenge: this.challenge,
      video,
    });
  }

  get activeUntil(): number {
    return this.interruptedAt ?? Date.now();
  }

  get dropped(): boolean {
    return this.transportLost;
  }

  get receiver(): RTCRtpReceiver | null {
    return this.videoReceiver;
  }

  get sound(): MediaStreamTrack | null {
    return this.soundTrack;
  }

  connected(): Promise<undefined> {
    const failed = this.ending.promise.then((error) => {
      throw error;
    });
    return Promise.race([this.established.promise, failed]);
  }

  ended(): Promise<Error> {
    return this.ending.promise;
  }

  async readStats(): Promise<RTCStatsReport | null> {
    if (!this.connection || this.isOver()) return null;
    return this.usage.read(this.connection);
  }

  dispose(): void {
    this.fail(new OpenDeskError("connection-lost", "The connection was closed"));
  }

  private isOver(): boolean {
    return this.lifetime.signal.aborted;
  }

  private fail(error: Error): void {
    if (this.isOver()) return;
    this.lifetime.abort();
    this.unsubscribe();
    clearTimeout(this.routeTimer);
    clearTimeout(this.dropTimer);
    clearTimeout(this.controlTimer);
    if (this.connection) {
      this.options.meter.finishWith(this.usage.read(this.connection));
      this.connection.close();
    }
    this.ending.resolve(error);
  }

  private lose(): void {
    if (this.isOver()) return;
    this.transportLost = this.isConnected;
    this.fail(
      this.isConnected
        ? new OpenDeskError("connection-lost", "The connection to the host dropped")
        : new RouteError("connection-failed", this.candidateError),
    );
  }

  private establish(): void {
    if (
      this.isConnected ||
      !this.controlOpen ||
      this.connection?.connectionState !== "connected" ||
      this.isOver()
    )
      return;
    clearTimeout(this.routeTimer);
    this.candidateError = undefined;
    this.isConnected = true;
    this.established.resolve(undefined);
  }

  private receive(message: ToViewer): void {
    if (!isAddressedTo(message, this.options)) return;
    switch (message.type) {
      case "session.ice":
        this.create(message);
        break;
      case "session.offer":
        this.answer(message).catch((cause: unknown) =>
          this.fail(new RouteError("connection-failed", cause)),
        );
        break;
      case "session.candidate":
        this.addCandidate(message.candidate);
        break;
      case "session.reject":
        this.fail(new OpenDeskError(message.code, `The host refused the session: ${message.code}`));
        break;
      case "session.end":
        this.handleEnd(message.code);
        break;
      case "server.error":
        this.handleServerError(message.code, message.message);
        break;
      case "server.presence":
        if (!message.hostOnline) this.loseHost();
        break;
      case "server.ready":
        break;
    }
  }

  private loseSignaling(error: OpenDeskError): void {
    const isDrop = this.isConnected && error.code === "server-unreachable";
    this.fail(isDrop ? new OpenDeskError("connection-lost", error.message) : error);
  }

  private loseHost(): void {
    if (this.isConnected) return;
    this.fail(new OpenDeskError("host-offline", "The host is offline"));
  }

  private handleEnd(code: EndCode): void {
    switch (code) {
      case "replaced":
        this.fail(new OpenDeskError("replaced", "Another viewer took over this session"));
        break;
      case "host-stopped":
        this.fail(new OpenDeskError("host-stopped", "The host ended the session"));
        break;
      case "tampered":
        this.fail(new OpenDeskError("tampered", "The host could not verify this viewer"));
        break;
      case "host-disconnected":
        this.loseHost();
        break;
      case "internal":
      case "viewer-left":
        this.fail(new OpenDeskError("connection-lost", "The host dropped the session"));
        break;
      case "route-failed":
        this.lose();
        break;
      case "access-removed":
        break;
    }
  }

  private handleServerError(code: ServerErrorCode, message: string): void {
    if (this.isConnected) return;
    switch (code) {
      case "route-unavailable":
      case "relay-limit":
        this.fail(new RouteError(code));
        break;
      case "host-offline":
        this.loseHost();
        break;
      case "rate-limited":
        this.fail(new OpenDeskError("rate-limited", message));
        break;
      case "bad-message":
      case "internal":
        this.fail(new OpenDeskError("server-error", message));
        break;
    }
  }

  private create({ iceServers, relayOnly }: Ice): void {
    if (this.connection) return;
    const connection = new RTCPeerConnection({
      iceServers: iceServers.map(toRtcServer),
      iceTransportPolicy: relayOnly || isRelayRoute(this.options.route) ? "relay" : "all",
      bundlePolicy: "max-bundle",
    });
    this.connection = connection;
    const { signal } = this.lifetime;
    connection.addEventListener(
      "track",
      ({ track, receiver }) => {
        if (track.kind === "video") this.videoReceiver = receiver;
        if (track.kind === "audio") this.soundTrack = track;
      },
      { signal },
    );
    connection.addEventListener("datachannel", ({ channel }) => this.channels.adopt(channel), {
      signal,
    });
    connection.addEventListener("icecandidate", ({ candidate }) => this.shareCandidate(candidate), {
      signal,
    });
    connection.addEventListener(
      "connectionstatechange",
      () => this.follow(connection.connectionState),
      { signal },
    );
    this.created.resolve(connection);
  }

  private follow(state: RTCPeerConnectionState): void {
    switch (state) {
      case "connected":
        clearTimeout(this.dropTimer);
        this.dropTimer = undefined;
        if (this.controlOpen) this.interruptedAt = undefined;
        this.establish();
        break;
      case "disconnected":
        if (this.isConnected) {
          this.interruptedAt ??= Date.now();
          this.dropTimer ??= setTimeout(() => this.lose(), this.options.disconnectGraceMs);
        }
        break;
      case "failed":
      case "closed":
        this.lose();
        break;
      case "new":
      case "connecting":
        break;
    }
  }

  private async answer(offer: Offer): Promise<void> {
    if (this.hasOffer) return;
    this.hasOffer = true;
    const { machineId, hostKey, sessionId, sessionKey, attempt, signaling } = this.options;
    const identity = { machineId, sessionId, attempt };
    const isGenuine = await verifyDescription(
      hostKey,
      { ...identity, kind: "offer", challenge: this.challenge, sdp: offer.sdp },
      offer.signature,
    );
    if (!isGenuine) {
      this.fail(new OpenDeskError("tampered", "The offer was not signed by the expected host key"));
      return;
    }
    const connection = await this.created.promise;
    if (this.isOver()) return;
    await connection.setRemoteDescription({ type: "offer", sdp: offer.sdp });
    this.hasRemoteDescription = true;
    for (const candidate of this.remoteCandidates.splice(0)) this.addCandidate(candidate);
    const answer = await connection.createAnswer();
    const original = answer.sdp ?? "";
    let sdp = withStereoSound(original);
    try {
      await connection.setLocalDescription({ type: "answer", sdp });
    } catch (error) {
      if (this.isOver() || sdp === original) throw error;
      await connection.setLocalDescription(answer);
      sdp = original;
    }
    if (this.isOver()) return;
    const signature = await signDescription(sessionKey, {
      ...identity,
      kind: "answer",
      challenge: offer.challenge,
      sdp,
    });
    if (this.isOver()) return;
    signaling.send({ type: "session.answer", sessionId, attempt, sdp, signature });
    this.hasAnswered = true;
    for (const candidate of this.localCandidates.splice(0)) this.sendCandidate(candidate);
  }

  private addCandidate(candidate: Candidate | null): void {
    if (!this.connection || !this.hasRemoteDescription) {
      this.remoteCandidates.push(candidate);
      return;
    }
    this.connection
      .addIceCandidate(candidate && toRtcCandidate(candidate))
      .catch((cause: unknown) => {
        if (this.isConnected || this.isOver()) return;
        if (candidate && cause instanceof DOMException && cause.name === "OperationError") {
          this.candidateError = cause;
          return;
        }
        this.fail(new RouteError("connection-failed", cause));
      });
  }

  private shareCandidate(candidate: RTCIceCandidate | null): void {
    if (candidate?.candidate === "") return;
    const description = candidate && {
      candidate: candidate.candidate,
      sdpMid: candidate.sdpMid,
      sdpMLineIndex: candidate.sdpMLineIndex,
      usernameFragment: candidate.usernameFragment,
    };
    if (this.hasAnswered) this.sendCandidate(description);
    else this.localCandidates.push(description);
  }

  private sendCandidate(candidate: Candidate | null): void {
    const { signaling, sessionId, attempt } = this.options;
    signaling.send({ type: "session.candidate", sessionId, attempt, candidate });
  }
}
