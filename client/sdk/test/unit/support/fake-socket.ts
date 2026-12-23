import { FromViewer, parseMessage, type ToViewer } from "@dididesk/protocol";

export class FakeSocket extends EventTarget {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;
  static opened: FakeSocket[] = [];
  static onOpen: (socket: FakeSocket) => void = () => undefined;

  readyState = FakeSocket.CONNECTING;
  readonly url: URL;
  readonly sent: FromViewer[] = [];
  pings = 0;
  answersPings = true;
  onSent: (message: FromViewer) => void = () => undefined;

  constructor(
    url: string | URL,
    readonly protocols: string[],
  ) {
    super();
    this.url = new URL(url);
    FakeSocket.opened.push(this);
    queueMicrotask(() => FakeSocket.onOpen(this));
  }

  accept(): void {
    this.readyState = FakeSocket.OPEN;
    this.dispatchEvent(new Event("open"));
  }

  send(text: string): void {
    if (text === "ping") {
      this.pings += 1;
      if (this.answersPings) this.dispatchEvent(new MessageEvent("message", { data: "pong" }));
      return;
    }
    const message = parseMessage(FromViewer, text);
    if (!message) throw new Error(`the viewer sent an invalid message: ${text}`);
    this.sent.push(message);
    this.onSent(message);
  }

  deliver(message: ToViewer): void {
    if (this.readyState !== FakeSocket.OPEN) return;
    this.dispatchEvent(new MessageEvent("message", { data: JSON.stringify(message) }));
  }

  close(): void {
    this.readyState = FakeSocket.CLOSED;
  }

  drop(code = 1006): void {
    this.readyState = FakeSocket.CLOSED;
    this.dispatchEvent(new CloseEvent("close", { code }));
  }

  static reset(): void {
    FakeSocket.opened = [];
    FakeSocket.onOpen = () => undefined;
  }
}
