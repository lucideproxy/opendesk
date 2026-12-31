import {
  generateSigningKey,
  randomChallenge,
  signDescription,
  type SigningKey,
  verifyDescription,
} from "@opendesk/grants";
import {
  ControlFromViewer,
  type ControlFromHost,
  decodeGamepad,
  decodePointer,
  encodePointer,
  type FromHost,
  type FromViewer,
  type GamepadPacket,
  parseMessage,
  type PointerPacket,
  signalingProtocols,
  ToHost,
} from "@opendesk/protocol";
import { createTestPicture, PICTURE } from "./test-picture.ts";

type Request = Extract<FromViewer, { type: "session.request" }>;
type Answer = Extract<FromViewer, { type: "session.answer" }>;
type Session = { request: Request; peer: RTCPeerConnection; challenge: string };

export class FakeHost {
  readonly control: ControlFromViewer[] = [];
  readonly packets: PointerPacket[] = [];
  readonly gamepads: GamepadPacket[] = [];
  readonly ends: string[] = [];
  answersVerified = 0;
  private session: Session | null = null;
  private channels: { control: RTCDataChannel; pointer: RTCDataChannel } | null = null;
  private sequence = 0;

  private constructor(
    private readonly key: SigningKey,
    private readonly machineId: string,
    private readonly viewerKey: () => string,
    private readonly socket: WebSocket,
  ) {
    socket.addEventListener("message", ({ data }) => void this.receive(String(data)));
  }

  static async start(machineId: string, viewerKey: () => string): Promise<FakeHost> {
    const url = new URL(`/api/signal/${machineId}?role=host`, location.href);
    url.protocol = "ws:";
    const key = await generateSigningKey();
    const socket = new WebSocket(url, signalingProtocols("host.host.host"));
    await new Promise((resolve) => socket.addEventListener("open", resolve, { once: true }));
    return new FakeHost(key, machineId, viewerKey, socket);
  }

  get publicKey(): string {
    return this.key.publicKey;
  }

  dropPeer(): void {
    this.session?.peer.close();
  }

  forgetInput(): void {
    this.control.length = 0;
    this.packets.length = 0;
  }

  tell(message: ControlFromHost): void {
    this.channels?.control.send(JSON.stringify(message));
  }

  moveCursor(x: number, y: number): void {
    this.sequence += 1;
    this.channels?.pointer.send(encodePointer({ kind: "absolute", sequence: this.sequence, x, y }));
  }

  private send(message: FromHost): void {
    this.socket.send(JSON.stringify(message));
  }

  private async receive(text: string): Promise<void> {
    const message = parseMessage(ToHost, text);
    if (!message) return;
    if (message.type === "session.request") await this.offer(message);
    if (message.type === "session.answer") await this.accept(message);
    if (message.type === "session.end") this.ends.push(message.code);
    if (message.type === "session.candidate" && message.candidate) {
      const { candidate, sdpMid = null, sdpMLineIndex = null } = message.candidate;
      await this.session?.peer.addIceCandidate({ candidate, sdpMid, sdpMLineIndex });
    }
  }

  private async offer(request: Request): Promise<void> {
    const peer = new RTCPeerConnection();
    const challenge = randomChallenge();
    this.session = { request, peer, challenge };
    const { sessionId, attempt } = request;
    const transceiver = peer.addTransceiver(createTestPicture(), { direction: "sendonly" });
    const codecs = RTCRtpSender.getCapabilities("video")?.codecs ?? [];
    transceiver.setCodecPreferences(
      codecs.filter(
        ({ mimeType, sdpFmtpLine }) =>
          mimeType === "video/H264" && sdpFmtpLine?.includes("packetization-mode=1"),
      ),
    );
    this.openChannels(peer);
    const localCandidates: RTCIceCandidate[] = [];
    let hasOffered = false;
    const share = ({ candidate, sdpMid, sdpMLineIndex }: RTCIceCandidate) =>
      this.send({
        type: "session.candidate",
        sessionId,
        attempt,
        candidate: { candidate, sdpMid, sdpMLineIndex },
      });
    peer.addEventListener("icecandidate", ({ candidate }) => {
      if (!candidate?.candidate) return;
      if (hasOffered) share(candidate);
      else localCandidates.push(candidate);
    });
    const { sdp = "" } = await peer.createOffer();
    await peer.setLocalDescription({ type: "offer", sdp });
    const signature = await signDescription(this.key, {
      kind: "offer",
      machineId: this.machineId,
      sessionId,
      attempt,
      challenge: request.challenge,
      sdp,
    });
    this.send({ type: "session.offer", sessionId, attempt, sdp, challenge, signature });
    hasOffered = true;
    localCandidates.forEach(share);
  }

  private async accept({ sessionId, attempt, sdp, signature }: Answer): Promise<void> {
    if (this.session?.request.sessionId !== sessionId) return;
    const { peer, challenge } = this.session;
    const { machineId } = this;
    const isGenuine = await verifyDescription(
      this.viewerKey(),
      { kind: "answer", machineId, sessionId, attempt, challenge, sdp },
      signature,
    );
    if (!isGenuine) return;
    this.answersVerified += 1;
    await peer.setRemoteDescription({ type: "answer", sdp });
  }

  private openChannels(peer: RTCPeerConnection): void {
    const control = peer.createDataChannel("control");
    const pointer = peer.createDataChannel("pointer", { ordered: false, maxRetransmits: 0 });
    pointer.binaryType = "arraybuffer";
    this.channels = { control, pointer };
    const reply = (message: ControlFromHost) => control.send(JSON.stringify(message));
    control.addEventListener("open", () => reply({ type: "display", ...PICTURE }));
    control.addEventListener("message", ({ data }) => {
      const message = parseMessage(ControlFromViewer, String(data));
      if (!message) return;
      this.control.push(message);
      if (message.type === "ping") reply({ ...message, type: "pong" });
      if (message.type === "gamepad" && message.layout !== "off") {
        reply({ type: "gamepad", layout: message.layout, status: "ready" });
      }
    });
    pointer.addEventListener("message", ({ data }) => {
      if (!(data instanceof ArrayBuffer)) return;
      const bytes = new Uint8Array(data);
      const packet = decodePointer(bytes);
      if (packet) this.packets.push(packet);
      const gamepad = decodeGamepad(bytes);
      if (gamepad) this.gamepads.push(gamepad);
    });
  }
}
