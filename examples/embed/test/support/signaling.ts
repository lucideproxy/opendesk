import * as v from "valibot";

const Ready = v.object({ type: v.literal("server.ready"), hostOnline: v.boolean() });
const Disconnect = v.object({ type: v.literal("server.disconnect") });

export type Socket = {
  hostOnline: boolean;
  closed: Promise<number>;
  toldToDisconnect: Promise<void>;
  close: () => void;
};

export function openSignaling(
  origin: string,
  machineId: string,
  role: "host" | "viewer",
  token: string,
): Promise<Socket | null> {
  const url = `${origin.replace(/^http/, "ws")}/api/signal/${machineId}?role=${role}`;
  const socket = new WebSocket(url, ["dididesk.v1", `auth.${token}`]);
  const closed = new Promise<number>((resolve) => {
    socket.addEventListener("close", (event) => resolve(event.code));
  });
  const toldToDisconnect = new Promise<void>((resolve) => {
    socket.addEventListener("message", (event) => {
      if (v.is(Disconnect, JSON.parse(String(event.data)))) resolve();
    });
  });
  return new Promise((resolve) => {
    socket.addEventListener("message", (event) => {
      const message = v.safeParse(Ready, JSON.parse(String(event.data)));
      if (!message.success) return;
      const { hostOnline } = message.output;
      resolve({ hostOnline, closed, toldToDisconnect, close: () => socket.close() });
    });
    void closed.then(() => resolve(null));
  });
}
