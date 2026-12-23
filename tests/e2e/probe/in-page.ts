import { TIMING_CELLS, timingCellSize } from "@dididesk/protocol";
import { type LastFrame, Recorder } from "./recorder.ts";
import type { ProbeReport } from "./report.ts";

export type Probe = {
  restart(): void;
  report(): ProbeReport;
  last(): LastFrame | null;
};

declare global {
  interface Window {
    didideskProbe: Probe;
  }
}

function rowReader() {
  const canvas = new OffscreenCanvas(TIMING_CELLS, 1);
  const context = canvas.getContext("2d", { willReadFrequently: false });
  if (!context) throw new Error("no 2d context for the latency probe");
  context.imageSmoothingEnabled = false;
  return (video: HTMLVideoElement) => {
    const cell = timingCellSize(video.videoWidth);
    context.drawImage(video, 0, 0, TIMING_CELLS * cell, cell, 0, 0, TIMING_CELLS, 1);
    return context.getImageData(0, 0, TIMING_CELLS, 1).data;
  };
}

function install(): Probe {
  const read = rowReader();
  const watched = new WeakSet<HTMLVideoElement>();
  let recorder = new Recorder();

  const onFrame =
    (video: HTMLVideoElement): VideoFrameRequestCallback =>
    (_now, metadata) => {
      const started = performance.now();
      const pixels = read(video);
      recorder.add({
        pixels,
        width: video.videoWidth,
        height: video.videoHeight,
        displayedAt: Date.now() + (metadata.expectedDisplayTime - started),
        presentedFrames: metadata.presentedFrames,
        costMs: performance.now() - started,
      });
      video.requestVideoFrameCallback(onFrame(video));
    };

  const watchVideos = () => {
    for (const video of document.querySelectorAll("video")) {
      if (watched.has(video)) continue;
      watched.add(video);
      video.requestVideoFrameCallback(onFrame(video));
    }
  };
  new MutationObserver(watchVideos).observe(document, { childList: true, subtree: true });
  watchVideos();

  return {
    restart: () => {
      recorder = new Recorder();
    },
    report: () => recorder.report(),
    last: () => recorder.last,
  };
}

window.didideskProbe = install();
