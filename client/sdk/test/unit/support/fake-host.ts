import {
  generateSigningKey,
  randomChallenge,
  signDescription,
  signGrant,
  type SigningKey,
  type Permission,
} from "@opendesk/grants";
import type { FromViewer, Route, ToViewer } from "@opendesk/protocol";
import { FakePeerConnection, OPUS_SDP } from "./fake-peer.ts";
import { FakeSocket } from "./fake-socket.ts";

export const MACHINE_ID = "machine_0123456789AB";
export const OFFER_SDP = "v=0\r\na=fingerprint:sha-256 HOST\r\n";

export type Request = Extract<FromViewer, { type: "session.request" }>;
export type Answer = Extract<FromViewer, { type: "session.answer" }>;

export class FakeHost {
  isOnline = true;
  sharesSound = false;
  acceptsSockets = true;
  routes: Route[] = ["cloudflare", "coturn", "direct"];
  routeTimeoutMs = 500;
  readonly delayControl = new Set<Route>();
  workingRoutes = new Set<Route>(["cloudflare", "coturn", "direct"]);
  permissions: Permission[] = ["view", "control"];
  readonly challenge = randomChallenge();
  readonly grantRequests: string[] = [];
  readonly requests: Request[] = [];
  readonly answers: Answer[] = [];
  readonly ends: FromViewer[] = [];
  handle: (request: Request, socket: FakeSocket) => Promise<void> | void;

  private constructor(
    readonly key: SigningKey,
    private readonly issuer: SigningKey,
  ) {
    this.handle = (request, socket) => this.offer(request, socket);
    FakeSocket.reset();
    FakePeerConnection.reset();
    FakeSocket.onOpen = (socket) => this.accept(socket);
  }

  static async start(): Promise<FakeHost> {
    return new FakeHost(await generateSigningKey(), await generateSigningKey());
  }

  get socket(): FakeSocket {
    const socket = FakeSocket.opened.at(-1);
    if (!socket) throw new Error("the viewer opened no socket");
    return socket;
  }

  get peer(): FakePeerConnection {
    const peer = FakePeerConnection.created.at(-1);
    if (!peer) throw new Error("the viewer created no peer connection");
    return peer;
  }

  get lastRequest(): Request {
    const request = this.requests.at(-1);
    if (!request) throw new Error("the viewer sent no request");
    return request;
  }

  getGrant = ({ viewerKey }: { viewerKey: string }): Promise<string> => {
    this.grantRequests.push(viewerKey);
    return signGrant(this.issuer, {
      sub: "user-1",
      aud: MACHINE_ID,
      vk: viewerKey,
      perm: this.permissions,
    });
  };

  tell(message: ToViewer): void {
    this.socket.deliver(message);
  }

  sendIce({ sessionId, attempt, route }: Request, socket: FakeSocket): void {
    const relayOnly = route !== "direct";
    socket.deliver({
      type: "session.ice",
      sessionId,
      attempt,
      route,
      relayOnly,
      iceServers: [{ urls: ["turn:turn.example.com"], username: "user", credential: "secret" }],
    });
  }

  async signedOffer(
    { sessionId, attempt, challenge }: Request,
    key = this.key,
  ): Promise<Extract<ToViewer, { type: "session.offer" }>> {
    const sdp = this.sharesSound ? `${OFFER_SDP}${OPUS_SDP}` : OFFER_SDP;
    const signature = await signDescription(key, {
      kind: "offer",
      machineId: MACHINE_ID,
      sessionId,
      attempt,
      challenge,
      sdp,
    });
    return {
      type: "session.offer",
      sessionId,
      attempt,
      sdp,
      challenge: this.challenge,
      signature,
    };
  }

  async offer(request: Request, socket: FakeSocket): Promise<void> {
    this.sendIce(request, socket);
    socket.deliver(await this.signedOffer(request));
  }

  private accept(socket: FakeSocket): void {
    if (!this.acceptsSockets) {
      socket.drop();
      return;
    }
    socket.onSent = (message) => void this.receive(message, socket);
    socket.accept();
    socket.deliver({
      type: "server.ready",
      role: "viewer",
      machineId: MACHINE_ID,
      hostOnline: this.isOnline,
      routes: this.routes,
      routeTimeoutMs: this.routeTimeoutMs,
    });
  }

  private async receive(message: FromViewer, socket: FakeSocket): Promise<void> {
    if (message.type === "session.end") this.ends.push(message);
    if (message.type === "session.request") {
      this.requests.push(message);
      await this.handle(message, socket);
    }
    if (message.type !== "session.answer") return;
    this.answers.push(message);
    if (!this.workingRoutes.has(this.lastRequest.route)) return;
    const { peer } = this;
    queueMicrotask(() => {
      if (this.delayControl.has(this.lastRequest.route)) peer.control.readyState = "connecting";
      peer.openChannels();
      peer.become("connected");
    });
  }
}
