import { afterEach, beforeEach, describe, expect, mock, spyOn, test } from "bun:test";
import { DitherCanvas, DitherThumb } from "../src";
import { playWhileVisible } from "../src/dither/playback";
import { find, findAs, render } from "./support/render";

class FakeMotionQuery extends EventTarget {
  matches = false;
  set(matches: boolean) {
    this.matches = matches;
    this.dispatchEvent(new Event("change"));
  }
}

let motion: FakeMotionQuery;
let reportVisible: (visible: boolean) => void;
let frames: Map<number, FrameRequestCallback>;
let hidden = false;
let now = 0;
const originals = {
  IntersectionObserver: globalThis.IntersectionObserver,
  requestAnimationFrame: globalThis.requestAnimationFrame,
  cancelAnimationFrame: globalThis.cancelAnimationFrame,
};

function advance(milliseconds: number): void {
  now += milliseconds;
  const due = [...frames.values()];
  frames.clear();
  for (const callback of due) callback(now);
}

beforeEach(() => {
  motion = new FakeMotionQuery();
  frames = new Map();
  hidden = false;
  now = performance.now();
  let nextId = 1;
  spyOn(window, "matchMedia").mockReturnValue(motion as unknown as MediaQueryList);
  Object.defineProperty(document, "hidden", { configurable: true, get: () => hidden });
  Object.assign(globalThis, {
    requestAnimationFrame: (callback: FrameRequestCallback) => {
      nextId += 1;
      frames.set(nextId, callback);
      return nextId;
    },
    cancelAnimationFrame: (id: number) => frames.delete(id),
    IntersectionObserver: class {
      constructor(callback: (entries: { isIntersecting: boolean }[]) => void) {
        reportVisible = (isIntersecting) => callback([{ isIntersecting }]);
      }
      observe = mock();
      disconnect = mock();
    },
  });
});

afterEach(() => {
  mock.restore();
  Object.assign(globalThis, originals);
  Reflect.deleteProperty(document, "hidden");
});

describe("playWhileVisible", () => {
  test("draws one still, then only runs on screen in a visible tab", () => {
    const draw = mock();
    const stop = playWhileVisible(document.body, draw);
    expect(draw).toHaveBeenCalledTimes(1);
    expect(frames.size).toBe(0);
    reportVisible(true);
    advance(100);
    advance(100);
    expect(draw).toHaveBeenCalledTimes(3);
    reportVisible(false);
    expect(frames.size).toBe(0);
    reportVisible(true);
    expect(frames.size).toBe(1);
    hidden = true;
    document.dispatchEvent(new Event("visibilitychange"));
    expect(frames.size).toBe(0);
    hidden = false;
    document.dispatchEvent(new Event("visibilitychange"));
    expect(frames.size).toBe(1);
    stop();
    expect(frames.size).toBe(0);
  });

  test("resumes where it paused instead of jumping ahead", () => {
    const draw = mock();
    playWhileVisible(document.body, draw);
    reportVisible(true);
    advance(100);
    const before = draw.mock.lastCall?.[0] as number;
    reportVisible(false);
    now += 60_000;
    reportVisible(true);
    advance(100);
    const after = draw.mock.lastCall?.[0] as number;
    expect(after - before).toBeGreaterThan(0);
    expect(after - before).toBeLessThan(0.2);
  });

  test("holds one frame under reduced motion, including when it is turned on later", () => {
    motion.matches = true;
    const draw = mock();
    playWhileVisible(document.body, draw);
    reportVisible(true);
    expect(frames.size).toBe(0);
    expect(draw).toHaveBeenCalledTimes(1);
    motion.set(false);
    expect(frames.size).toBe(1);
    advance(100);
    motion.set(true);
    expect(frames.size).toBe(0);
    expect(draw.mock.lastCall).toEqual(draw.mock.calls[0]);
  });
});

function fakeContext() {
  return {
    createImageData: (width: number, height: number) => ({
      width,
      height,
      data: new Uint8ClampedArray(width * height * 4),
    }),
    putImageData: mock(),
  };
}

describe("dither components", () => {
  test("art follows the ramp its styles set", () => {
    const context = fakeContext();
    spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(
      context as unknown as CanvasRenderingContext2D,
    );
    const levels = Array.from({ length: 7 }, (_, index) => `--dither-${index + 1}`);
    const style = Object.fromEntries(levels.map((level) => [level, "#00ff00"]));
    render(<DitherThumb seed="mch_01" size={44} style={style} />);
    const image = context.putImageData.mock.lastCall?.[0] as ImageData | undefined;
    const data = [...(image?.data ?? [])];
    const painted = Array.from({ length: data.length / 4 }, (_, index) =>
      [...data.slice(index * 4, index * 4 + 4)].join(),
    );
    expect(new Set(painted)).toEqual(new Set(["0,0,0,0", "0,255,0,255"]));
  });

  test("a thumb paints once, never animates and repaints for a new seed", () => {
    const context = fakeContext();
    spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(context as never);
    const view = render(<DitherThumb seed="mch_01" size={44} />);
    expect(context.putImageData).toHaveBeenCalledTimes(1);
    expect(findAs(HTMLCanvasElement, "canvas").width).toBe(22);
    expect(frames.size).toBe(0);
    view.update(<DitherThumb seed="mch_01" size={44} />);
    expect(context.putImageData).toHaveBeenCalledTimes(1);
    view.update(<DitherThumb seed="mch_02" size={44} />);
    expect(context.putImageData).toHaveBeenCalledTimes(2);
  });

  test("stays quiet when the browser has no canvas context", () => {
    spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
    expect(() => render(<DitherThumb seed="mch_01" />)).not.toThrow();
  });

  test("is decoration unless it is given a label", () => {
    const view = render(<DitherCanvas scene="desk" />);
    const frame = find(".ui-dither");
    expect(frame.getAttribute("aria-hidden")).toBe("true");
    view.update(<DitherCanvas scene="desk" label="A desk at night" />);
    expect(frame.getAttribute("role")).toBe("img");
    expect(frame.getAttribute("aria-label")).toBe("A desk at night");
  });
});
