import { ControlFromViewer, type ControlFromHost, parseMessage } from "@opendesk/protocol";

export class FakeChannel extends EventTarget {
  readyState: RTCDataChannelState = "open";
  readonly sent: (string | Uint8Array)[] = [];

  constructor(readonly label: string) {
    super();
  }

  send(data: string | Uint8Array): void {
    this.sent.push(data);
  }

  get control(): ControlFromViewer[] {
    return this.sent.map((data) => {
      const message = typeof data === "string" ? parseMessage(ControlFromViewer, data) : null;
      if (!message) throw new Error(`the viewer sent an invalid control message: ${String(data)}`);
      return message;
    });
  }

  get packets(): Uint8Array[] {
    return this.sent.filter((data) => data instanceof Uint8Array);
  }

  deliver(message: ControlFromHost): void {
    this.dispatchEvent(new MessageEvent("message", { data: JSON.stringify(message) }));
  }
}

export const OPUS_SDP =
  "m=audio 9 UDP/TLS/RTP/SAVPF 111\r\na=rtpmap:111 opus/48000/2\r\na=fmtp:111 minptime=10;useinbandfec=1\r\n";

export class FakePeerConnection extends EventTarget {
  static requireOriginalAnswer = false;
  static created: FakePeerConnection[] = [];

  connectionState: RTCPeerConnectionState = "new";
  remoteDescription: RTCSessionDescriptionInit | null = null;
  localDescription: RTCSessionDescriptionInit | null = null;
  stats = new Map<string, Record<string, unknown>>();
  readonly candidates: unknown[] = [];
  readonly control = new FakeChannel("control");
  readonly pointer = new FakeChannel("pointer");
  readonly receiver = {
    track: { kind: "video" },
    jitterBufferTarget: null as number | null,
    playoutDelayHint: null as number | null,
  };

  readonly soundTrack = { kind: "audio" };

  constructor(readonly configuration: RTCConfiguration) {
    super();
    FakePeerConnection.created.push(this);
  }

  get hasSound(): boolean {
    return this.remoteDescription?.sdp?.includes("m=audio") ?? false;
  }

  setRemoteDescription(description: RTCSessionDescriptionInit): Promise<void> {
    this.remoteDescription = description;
    const { receiver } = this;
    this.dispatchEvent(Object.assign(new Event("track"), { track: receiver.track, receiver }));
    if (this.hasSound) {
      const track = this.soundTrack;
      this.dispatchEvent(Object.assign(new Event("track"), { track, receiver: { track } }));
    }
    return Promise.resolve();
  }

  createAnswer(): Promise<RTCSessionDescriptionInit> {
    const sdp = `v=0\r\na=fingerprint:sha-256 VIEWER\r\n${this.hasSound ? OPUS_SDP : ""}`;
    return Promise.resolve({ type: "answer", sdp });
  }

  setLocalDescription(description: RTCSessionDescriptionInit): Promise<void> {
    if (FakePeerConnection.requireOriginalAnswer && description.sdp?.includes("stereo=1")) {
      return Promise.reject(
        new DOMException("browser requires the original answer", "InvalidModificationError"),
      );
    }
    this.localDescription = description;
    this.offerCandidate("candidate:9 1 udp 1 192.0.2.9 9 typ host");
    return Promise.resolve();
  }

  addIceCandidate(candidate: unknown): Promise<void> {
    if (!this.remoteDescription) return Promise.reject(new Error("no remote description"));
    this.candidates.push(candidate);
    return Promise.resolve();
  }

  getStats(): Promise<Map<string, Record<string, unknown>>> {
    return Promise.resolve(this.stats);
  }

  close(): void {
    this.connectionState = "closed";
  }

  offerCandidate(candidate: string): void {
    const description = { candidate, sdpMid: "0", sdpMLineIndex: 0, usernameFragment: "abcd" };
    this.dispatchEvent(Object.assign(new Event("icecandidate"), { candidate: description }));
  }

  become(state: RTCPeerConnectionState): void {
    this.connectionState = state;
    this.dispatchEvent(new Event("connectionstatechange"));
  }

  openChannels(): void {
    for (const channel of [this.control, this.pointer]) {
      this.dispatchEvent(Object.assign(new Event("datachannel"), { channel }));
    }
  }

  static reset(): void {
    FakePeerConnection.requireOriginalAnswer = false;
    FakePeerConnection.created = [];
  }
}
