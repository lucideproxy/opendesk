import { type ControlFromViewer, MAX_VIEWPORT_SIDE } from "@dididesk/protocol";
import type { Size } from "../input/content-box.ts";

const SETTLE_MS = 500;

export type ViewportReporterOptions = {
  video: HTMLVideoElement;
  isPaused: () => boolean;
  send: (message: ControlFromViewer) => void;
};

export class ViewportReporter {
  private reported: Size | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private readonly resizeObserver: ResizeObserver;

  constructor(private readonly options: ViewportReporterOptions) {
    this.resizeObserver = new ResizeObserver(() => this.reportSoon());
    this.resizeObserver.observe(options.video);
  }

  startOver(): void {
    this.reported = null;
    this.report();
  }

  reportSoon(): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.report(), SETTLE_MS);
  }

  dispose(): void {
    clearTimeout(this.timer);
    this.resizeObserver.disconnect();
  }

  private report(): void {
    const { video, isPaused, send } = this.options;
    const width = Math.min(video.offsetWidth, MAX_VIEWPORT_SIDE);
    const height = Math.min(video.offsetHeight, MAX_VIEWPORT_SIDE);
    if (isPaused() || width === 0 || height === 0) return;
    if (this.reported?.width === width && this.reported.height === height) return;
    this.reported = { width, height };
    send({ type: "viewport", width, height });
  }
}
