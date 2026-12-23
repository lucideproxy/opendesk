import { ControlFromViewer, type ControlFromHost, parseMessage } from "@dididesk/protocol";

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

export class FakePeerConnection extends EventTarget {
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

  constructor(readonly configuration: RTCConfiguration) {
    super();
    FakePeerConnection.created.push(this);
  }

  setRemoteDescription(description: RTCSessionDescriptionInit): Promise<void> {
    this.remoteDescription = description;
    const { receiver } = this;
    this.dispatchEvent(Object.assign(new Event("track"), { track: receiver.track, receiver }));
    return Promise.resolve();
  }

  createAnswer(): Promise<RTCSessionDescriptionInit> {
    return Promise.resolve({ type: "answer", sdp: "v=0\r\na=fingerprint:sha-256 VIEWER\r\n" });
  }

  setLocalDescription(description: RTCSessionDescriptionInit): Promise<void> {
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
    FakePeerConnection.created = [];
  }
}
