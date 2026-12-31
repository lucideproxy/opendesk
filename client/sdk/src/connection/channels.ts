import {
  ControlFromHost,
  type ControlFromViewer,
  decodePointer,
  parseMessage,
  type PointerPacket,
} from "@opendesk/protocol";

export type ChannelHandlers = {
  opened: (channels: Channels) => void;
  message: (message: ControlFromHost) => void;
  pointer: (packet: PointerPacket) => void;
  closed: () => void;
};

export class Channels {
  private control: RTCDataChannel | null = null;
  private pointer: RTCDataChannel | null = null;

  constructor(
    private readonly handlers: ChannelHandlers,
    private readonly signal: AbortSignal,
  ) {}

  adopt(channel: RTCDataChannel): void {
    if (channel.label === "pointer" && !this.pointer) this.adoptPointer(channel);
    if (channel.label === "control" && !this.control) this.adoptControl(channel);
  }

  sendControl(message: ControlFromViewer): void {
    if (this.control?.readyState !== "open" || this.signal.aborted) return;
    try {
      this.control.send(JSON.stringify(message));
    } catch {
      this.control = null;
      this.handlers.closed();
    }
  }

  sendPointer(packet: Uint8Array<ArrayBuffer>): void {
    if (this.pointer?.readyState !== "open" || this.signal.aborted) return;
    try {
      this.pointer.send(packet);
    } catch {
      this.pointer = null;
      this.handlers.closed();
    }
  }

  private adoptPointer(channel: RTCDataChannel): void {
    this.pointer = channel;
    channel.binaryType = "arraybuffer";
    channel.addEventListener("message", (event) => this.receivePointer(event.data), {
      signal: this.signal,
    });
  }

  private adoptControl(channel: RTCDataChannel): void {
    this.control = channel;
    const { signal } = this;
    channel.addEventListener("message", (event) => this.receive(event.data), { signal });
    channel.addEventListener("close", this.handlers.closed, { signal });
    const opened = () => this.handlers.opened(this);
    if (channel.readyState === "open") opened();
    else channel.addEventListener("open", opened, { signal });
  }

  private receivePointer(data: unknown): void {
    if (!(data instanceof ArrayBuffer)) return;
    const packet = decodePointer(new Uint8Array(data));
    if (packet) this.handlers.pointer(packet);
  }

  private receive(data: unknown): void {
    if (typeof data !== "string") return;
    const message = parseMessage(ControlFromHost, data);
    if (message) this.handlers.message(message);
  }
}
