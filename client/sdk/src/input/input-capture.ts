import type { OpenDeskError } from "../errors.ts";
import { contentBox, type Size } from "./content-box.ts";
import { KeyboardLock } from "./keyboard-lock.ts";
import { KeyboardTracker } from "./keyboard.ts";
import type { PictureZoom } from "./picture-zoom.ts";
import { PointerTracker } from "./pointer.ts";
import { type KeyboardState, ScreenKeyboard } from "./screen-keyboard.ts";
import type { InputSink } from "./sink.ts";
import { TouchGestures } from "./touch-gestures.ts";
import { wheelPixels } from "./wheel.ts";

const POINTER_EVENTS = ["pointerdown", "pointermove", "pointerup"] as const;
const BROWSER_ACTIONS = ["mousedown", "mouseup", "auxclick", "contextmenu", "dragstart"] as const;

export type InputCaptureOptions = {
  surface: HTMLElement;
  video: HTMLVideoElement;
  sink: InputSink;
  display: () => Size | null;
  hostWidth: () => number | null;
  zoom: PictureZoom;
  keyboardChanged: (state: KeyboardState) => void;
  report: (error: OpenDeskError) => void;
};

export class InputCapture {
  readonly screenKeyboard: ScreenKeyboard;
  private readonly lifetime = new AbortController();
  private readonly pointer: PointerTracker;
  private readonly touch: TouchGestures;
  private readonly keyboard: KeyboardTracker;
  private readonly keyboardLock: KeyboardLock;

  constructor(private readonly options: InputCaptureOptions) {
    const { surface, video, sink, display, zoom, keyboardChanged, report } = options;
    this.pointer = new PointerTracker(
      surface,
      sink,
      () => contentBox(video, display()),
      () => zoom.frame(),
    );
    this.touch = new TouchGestures({
      pointer: this.pointer,
      zoom,
      scroll: (dx, dy) => this.scrollByTouch(dx, dy),
    });
    this.keyboard = new KeyboardTracker(sink);
    this.screenKeyboard = new ScreenKeyboard({ surface, sink, changed: keyboardChanged });
    this.keyboardLock = new KeyboardLock(surface, report);
    this.listenToSurface();
    this.listenToPage();
    this.keyboardLock.sync();
  }

  movePointer(dx: number, dy: number): void {
    this.pointer.moveBy(dx, dy);
  }

  dispose(): void {
    if (this.lifetime.signal.aborted) return;
    this.lifetime.abort();
    this.release();
    this.screenKeyboard.dispose();
    this.pointer.dispose();
    this.keyboardLock.unlock();
  }

  private listenToSurface(): void {
    const { surface } = this.options;
    const { signal } = this.lifetime;
    surface.addEventListener(
      "pointerdown",
      (event) => {
        if (this.screenKeyboard.isOpen) this.screenKeyboard.startOver();
        else surface.focus({ preventScroll: true });
        this.keyboard.releaseLostModifiers(event);
      },
      { signal },
    );
    for (const name of POINTER_EVENTS) {
      surface.addEventListener(name, (event) => this.follow(event), { signal });
    }
    for (const name of BROWSER_ACTIONS) {
      surface.addEventListener(name, (event) => event.preventDefault(), { signal });
    }
    const release = () => this.release();
    surface.addEventListener("lostpointercapture", () => this.pointer.releaseUnlessLocked(), {
      signal,
    });
    surface.addEventListener("pointercancel", release, { signal });
    surface.addEventListener("blur", release, { signal });
    surface.addEventListener("keydown", (event) => this.keyboard.track(event), { signal });
    surface.addEventListener("keyup", (event) => this.keyboard.track(event), { signal });
    surface.addEventListener("wheel", (event) => this.scroll(event), { signal, passive: false });
  }

  private listenToPage(): void {
    const { ownerDocument } = this.options.surface;
    const { signal } = this.lifetime;
    ownerDocument.defaultView?.addEventListener("blur", () => this.release(), { signal });
    ownerDocument.addEventListener(
      "visibilitychange",
      () => {
        if (ownerDocument.hidden) this.release();
      },
      { signal },
    );
    ownerDocument.addEventListener("pointerlockchange", () => this.pointer.releaseUnlessLocked(), {
      signal,
    });
    ownerDocument.addEventListener("fullscreenchange", () => this.keyboardLock.sync(), { signal });
  }

  private follow(event: PointerEvent): void {
    if (event.pointerType === "touch") {
      this.touch.track(event);
      return;
    }
    this.touch.stopGliding();
    this.pointer.track(event);
  }

  private scrollByTouch(dx: number, dy: number): void {
    const { video, sink, display, hostWidth } = this.options;
    const box = contentBox(video, display());
    if (!box) return;
    const scale = (hostWidth() ?? video.videoWidth) / box.width;
    sink.sendControl({ type: "wheel", dx: dx * scale, dy: dy * scale });
  }

  private scroll(event: WheelEvent): void {
    event.preventDefault();
    const isPinch = event.ctrlKey && !this.keyboard.isHoldingControl;
    if (isPinch) return;
    const { video, sink } = this.options;
    const { width, height } = video.getBoundingClientRect();
    const { dx, dy } = wheelPixels(event, { width, height });
    if (dx !== 0 || dy !== 0) sink.sendControl({ type: "wheel", dx, dy });
  }

  private release(): void {
    this.touch.cancel();
    const isHolding = this.pointer.isHolding || this.keyboard.isHolding;
    this.pointer.forgetHeld();
    this.keyboard.forgetHeld();
    if (isHolding) this.options.sink.sendControl({ type: "release" });
  }
}
