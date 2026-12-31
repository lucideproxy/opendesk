import { Window } from "happy-dom";

const SHARED = [
  "document",
  "localStorage",
  "navigator",
  "getComputedStyle",
  "PointerEvent",
  "KeyboardEvent",
  "WheelEvent",
  "MutationObserver",
] as const;

type Mutable = { value: unknown };

export type Page = {
  window: Window;
  video: HTMLVideoElement;
  surface: HTMLElement;
  frames: FrameClock;
  sound: Speaker;
  setDocument: (
    name: "pointerLockElement" | "fullscreenElement" | "hidden",
    value: unknown,
  ) => void;
  fire: (target: "window" | "document" | "surface", type: string) => void;
  restore: () => void;
};

export class FrameClock {
  private callbacks = new Map<number, (now: number) => void>();
  private nextId = 1;

  request = (callback: (now: number) => void): number => {
    this.callbacks.set(this.nextId, callback);
    this.nextId += 1;
    return this.nextId - 1;
  };

  cancel = (id: number): void => {
    this.callbacks.delete(id);
  };

  get waiting(): number {
    return this.callbacks.size;
  }

  tick(now = performance.now()): void {
    const due = [...this.callbacks.values()];
    this.callbacks.clear();
    for (const callback of due) callback(now);
  }
}

export class Speaker {
  readonly elements = new Set<HTMLAudioElement>();
  attempts = 0;
  start: () => Promise<void> = () => Promise.resolve();

  play(element: HTMLAudioElement): Promise<void> {
    this.elements.add(element);
    this.attempts += 1;
    return this.start();
  }

  get playing(): unknown[] {
    return [...this.elements].flatMap(({ srcObject }) =>
      srcObject instanceof FakeMediaStream ? srcObject.tracks : [],
    );
  }
}

class FakeMediaStream {
  constructor(readonly tracks: unknown[]) {}
}

class FakeResizeObserver {
  static readonly active = new Set<FakeResizeObserver>();

  constructor(readonly notify: () => void) {}

  observe(): void {
    FakeResizeObserver.active.add(this);
  }

  disconnect(): void {
    FakeResizeObserver.active.delete(this);
  }
}

export function reportResize(): void {
  for (const { notify } of FakeResizeObserver.active) notify();
}

export function defineValue(target: object, name: string, value: unknown): void {
  Object.defineProperty(target, name, { value, configurable: true, writable: true });
}

function setRect(element: HTMLElement, width: number, height: number): void {
  defineValue(element, "offsetWidth", width);
  defineValue(element, "offsetHeight", height);
  defineValue(element, "getBoundingClientRect", () => {
    const [x = 0, y = 0, scale = 1] = Array.from(
      element.style.transform.matchAll(/-?[\d.]+/g),
      Number,
    );
    const size = { width: width * scale, height: height * scale };
    return { left: x, top: y, right: x + size.width, bottom: y + size.height, x, y, ...size };
  });
}

export function sizeVideo(
  video: HTMLVideoElement,
  frame: { width: number; height: number },
  picture: { width: number; height: number },
): void {
  setRect(video, frame.width, frame.height);
  defineValue(video, "videoWidth", picture.width);
  defineValue(video, "videoHeight", picture.height);
}

export function openPage(): Page {
  const window = new Window({ url: "https://desk.example.com/" });
  const frames = new FrameClock();
  const replaced = new Map<string, Mutable | undefined>();
  const install = (name: string, value: unknown) => {
    const existing = Object.getOwnPropertyDescriptor(globalThis, name);
    replaced.set(name, existing ? { value: Reflect.get(globalThis, name) } : undefined);
    defineValue(globalThis, name, value);
  };
  for (const name of SHARED) install(name, window[name]);
  install("requestAnimationFrame", frames.request);
  install("cancelAnimationFrame", frames.cancel);
  install("MediaStream", FakeMediaStream);
  install("ResizeObserver", FakeResizeObserver);

  defineValue(PointerEvent.prototype, "getModifierState", () => false);

  const sound = new Speaker();
  const speakers = window.HTMLAudioElement.prototype;
  defineValue(speakers, "srcObject", null);
  defineValue(speakers, "play", function (this: HTMLAudioElement) {
    return sound.play(this);
  });
  const video = document.createElement("video");
  const surface = document.createElement("div");
  surface.append(video);
  document.body.append(surface);
  defineValue(video, "play", () => Promise.resolve());
  defineValue(video, "srcObject", null);
  defineValue(surface, "setPointerCapture", () => undefined);
  sizeVideo(video, { width: 800, height: 600 }, { width: 1920, height: 1080 });

  return {
    window,
    video,
    surface,
    frames,
    sound,
    setDocument: (name, value) => defineValue(document, name, value),
    fire: (target, type) => {
      const targets = { window, document, surface };
      Reflect.apply(targets[target].dispatchEvent, targets[target], [new window.Event(type)]);
    },
    restore: () => {
      for (const [name, previous] of replaced) {
        if (previous) defineValue(globalThis, name, previous.value);
        else Reflect.deleteProperty(globalThis, name);
      }
    },
  };
}
