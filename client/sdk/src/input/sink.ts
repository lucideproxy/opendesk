import type { ControlFromViewer } from "@dididesk/protocol";

export type InputSink = {
  sendControl: (message: ControlFromViewer) => void;
  sendPointer: (packet: Uint8Array<ArrayBuffer>) => void;
};
