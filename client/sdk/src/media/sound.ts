import type { ControlFromViewer } from "@opendesk/protocol";
import { OpenDeskError } from "../errors.ts";

export type SoundState = { available: boolean; muted: boolean };

export type SoundOptions = {
  document: Document;
  send: (message: ControlFromViewer) => void;
  changed: (state: SoundState) => void;
  report: (error: OpenDeskError) => void;
};

export class Sound {
  private readonly element: HTMLAudioElement;
  private track: MediaStreamTrack | null = null;
  private stream: MediaStream | null = null;
  private isMuted = true;

  constructor(private readonly options: SoundOptions) {
    this.element = options.document.createElement("audio");
  }

  get state(): SoundState {
    return { available: this.track !== null, muted: this.isMuted };
  }

  attach(track: MediaStreamTrack): void {
    this.track = track;
    if (!this.isMuted) this.play(track);
    this.announce();
    this.options.changed(this.state);
  }

  detach(): void {
    if (!this.track) return;
    this.track = null;
    this.silence();
    this.options.changed(this.state);
  }

  setMuted(muted: boolean): void {
    if (muted === this.isMuted) return;
    this.isMuted = muted;
    if (this.track) {
      if (muted) this.silence();
      else this.play(this.track);
      this.options.send({ type: "sound", on: !muted });
    }
    this.options.changed(this.state);
  }

  announce(): void {
    if (this.track && !this.isMuted) this.options.send({ type: "sound", on: true });
  }

  private play(track: MediaStreamTrack): void {
    const stream = new MediaStream([track]);
    this.stream = stream;
    this.element.srcObject = stream;
    this.element.play().catch((cause: unknown) => {
      if (this.stream !== stream) return;
      this.setMuted(true);
      this.options.report(
        new OpenDeskError("sound-blocked", "The browser did not start the sound", { cause }),
      );
    });
  }

  private silence(): void {
    this.stream = null;
    this.element.pause();
    this.element.srcObject = null;
  }
}
