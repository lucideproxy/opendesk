import {
  FromHost,
  FromViewer,
  parseMessage,
  type Route,
  SIGNALING_PROTOCOL,
  type ToHost,
  type ToViewer,
} from "@dididesk/protocol";

type Role = "host" | "viewer";
type Peer = { role: Role; machineId: string; isTampering: boolean };
type Socket = Bun.ServerWebSocket<Peer>;

const ROUTES: Route[] = ["direct"];
const SIGNAL_PATH = /^(\/tampering)?\/api\/signal\/([\w-]+)$/;
const rooms = new Map<string, Partial<Record<Role, Socket>>>();

const bundle = await Bun.build({
  entrypoints: [new URL("page/main.ts", import.meta.url).pathname],
  target: "browser",
});
const script = await bundle.outputs[0]?.text();
const SECURITY_POLICY = [
  "default-src 'none'",
  "script-src 'self'",
  "style-src 'self'",
  "connect-src 'self'",
  "img-src data:",
].join("; ");

function page(name: string): Promise<string> {
  return Bun.file(new URL(`page/${name}`, import.meta.url)).text();
}

const files = new Map([
  ["/", { type: "text/html", body: await page("index.html") }],
  ["/main.css", { type: "text/css", body: await page("main.css") }],
  ["/main.js", { type: "text/javascript", body: script }],
]);

function roomOf(machineId: string): Partial<Record<Role, Socket>> {
  const room = rooms.get(machineId) ?? {};
  rooms.set(machineId, room);
  return room;
}

function send(socket: Socket | undefined, message: ToHost | ToViewer): void {
  socket?.send(JSON.stringify(message));
}

function isLoopback(message: FromHost | FromViewer): boolean {
  if (message.type !== "session.candidate" || !message.candidate) return true;
  return message.candidate.candidate.includes(" 127.0.0.1 ");
}

function swapFingerprint(sdp: string): string {
  return sdp.replace(
    /a=fingerprint:sha-256 \S+/,
    `a=fingerprint:sha-256 ${Array.from({ length: 32 }, () => "AB").join(":")}`,
  );
}

function relayFromHost({ data }: Socket, text: string): void {
  const message = parseMessage(FromHost, text);
  if (!message || !isLoopback(message)) return;
  const { viewer } = roomOf(data.machineId);
  if (message.type === "session.offer" && viewer?.data.isTampering) {
    send(viewer, { ...message, sdp: swapFingerprint(message.sdp) });
    return;
  }
  send(viewer, message);
}

function relayFromViewer(viewer: Socket, text: string): void {
  const message = parseMessage(FromViewer, text);
  if (!message || !isLoopback(message)) return;
  if (message.type === "session.request") {
    const { sessionId, attempt, route } = message;
    send(viewer, {
      type: "session.ice",
      sessionId,
      attempt,
      route,
      relayOnly: false,
      iceServers: [],
    });
  }
  send(roomOf(viewer.data.machineId).host, message);
}

const server = Bun.serve<Peer>({
  port: 0,
  hostname: "127.0.0.1",
  fetch(request, listener) {
    const url = new URL(request.url);
    const file = files.get(url.pathname);
    if (file) {
      return new Response(file.body, {
        headers: { "content-type": file.type, "content-security-policy": SECURITY_POLICY },
      });
    }
    const [, tampering, machineId] = SIGNAL_PATH.exec(url.pathname) ?? [];
    if (!machineId) return new Response("missing", { status: 404 });
    const role = url.searchParams.get("role") === "host" ? "host" : "viewer";
    const isUpgraded = listener.upgrade(request, {
      data: { role, machineId, isTampering: tampering !== undefined },
      headers: { "sec-websocket-protocol": SIGNALING_PROTOCOL },
    });
    return isUpgraded ? undefined : new Response("not a socket", { status: 400 });
  },
  websocket: {
    open(socket) {
      const { role, machineId } = socket.data;
      const room = roomOf(machineId);
      room[role] = socket;
      send(socket, {
        type: "server.ready",
        role,
        machineId,
        hostOnline: room.host !== undefined,
        routes: ROUTES,
        routeTimeoutMs: 8000,
      });
    },
    message(socket, data) {
      if (typeof data !== "string") return;
      if (data === "ping") socket.send("pong");
      else if (socket.data.role === "host") relayFromHost(socket, data);
      else relayFromViewer(socket, data);
    },
  },
});

console.log(`listening ${server.url.href}`);
