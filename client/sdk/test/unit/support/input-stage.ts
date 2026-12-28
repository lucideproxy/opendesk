import {
  type ControlFromViewer,
  ControlFromViewer as ControlSchema,
  decodePointer,
  type PointerPacket,
} from "@opendesk/protocol";
import { is } from "valibot";
import type { OpenDeskError } from "../../../src/errors.ts";
import { InputCapture } from "../../../src/input/input-capture.ts";
import { PictureZoom } from "../../../src/input/picture-zoom.ts";
import type { KeyboardState, ScreenKeyboard } from "../../../src/input/screen-keyboard.ts";
import { claimSurface } from "../../../src/input/surface-claim.ts";
import { defineValue, openPage, type Page } from "./page.ts";

type PointerInit = Partial<
  Record<"clientX" | "clientY" | "buttons" | "movementX" | "movementY", number>
> & { isPrimary?: boolean };

type KeyInit = KeyboardEventInit & { isAltGraph?: boolean };

export class InputStage {
  readonly page: Page = openPage();
  readonly control: ControlFromViewer[] = [];
  readonly packets: PointerPacket[] = [];
  readonly errors: OpenDeskError[] = [];
  readonly keyboardStates: KeyboardState[] = [];
  hostWidth: number | null = null;
  zoom: PictureZoom | null = null;
  private capture: InputCapture | null = null;
  private time = 1000;
  private releaseSurface: (() => void) | null = null;
  private readonly physicallyDown = new Set<string>();

  start(): void {
    this.releaseSurface = claimSurface(this.page.surface);
    this.zoom = new PictureZoom(this.page.video, () => null);
    this.capture = new InputCapture({
      surface: this.page.surface,
      video: this.page.video,
      display: () => null,
      hostWidth: () => this.hostWidth,
      zoom: this.zoom,
      keyboardChanged: (state) => this.keyboardStates.push(state),
      report: (error) => this.errors.push(error),
      sink: {
        sendControl: (message) => {
          if (!is(ControlSchema, message)) throw new Error("invalid control message");
          this.control.push(message);
        },
        sendPointer: (bytes) => {
          const packet = decodePointer(bytes);
          if (!packet) throw new Error("invalid pointer packet");
          this.packets.push(packet);
        },
      },
    });
  }

  stop(): void {
    this.dispose();
    this.releaseSurface?.();
    this.page.restore();
  }

  dispose(): void {
    this.capture?.dispose();
    this.zoom?.dispose();
  }

  get keyboard(): ScreenKeyboard {
    if (!this.capture) throw new Error("the stage has not started");
    return this.capture.screenKeyboard;
  }

  touch(type: string, clientX: number, clientY: number, pointerId = 1, at = this.time): Event {
    const event = new PointerEvent(type, {
      pointerId,
      pointerType: "touch",
      isPrimary: pointerId === 1,
      buttons: type === "pointerup" ? 0 : 1,
      clientX,
      clientY,
      cancelable: true,
    });
    this.time = at;
    defineValue(event, "timeStamp", at);
    this.page.surface.dispatchEvent(event);
    return event;
  }

  tap(clientX: number, clientY: number, at = this.time): void {
    this.touch("pointerdown", clientX, clientY, 1, at);
    this.touch("pointerup", clientX, clientY, 1, at);
  }

  pointer(type: string, init: PointerInit = {}): Event {
    const { clientX = 0, clientY = 0, movementX = 0, movementY = 0 } = init;
    const event = new PointerEvent(type, {
      pointerId: 1,
      isPrimary: init.isPrimary ?? true,
      ...this.modifiers(),
      buttons: init.buttons ?? 0,
      clientX,
      clientY,
      movementX,
      movementY,
      cancelable: true,
    });
    this.page.surface.dispatchEvent(event);
    return event;
  }

  key(type: "keydown" | "keyup", code: string, init: KeyInit | boolean = {}): Event {
    if (type === "keydown") this.physicallyDown.add(code);
    else this.physicallyDown.delete(code);
    const { isAltGraph = false, ...change } = typeof init === "boolean" ? { repeat: init } : init;
    const event = new KeyboardEvent(type, {
      code,
      bubbles: true,
      cancelable: true,
      ...this.modifiers(),
      ...change,
    });
    defineValue(event, "getModifierState", (name: string) => name === "AltGraph" && isAltGraph);
    this.page.surface.dispatchEvent(event);
    return event;
  }

  moveToShadow(): { root: ShadowRoot; host: HTMLElement } {
    const host = document.createElement("section");
    const root = host.attachShadow({ mode: "open" });
    document.body.append(host);
    root.append(this.page.surface);
    return { root, host };
  }

  loseKeyUp(code: string): void {
    this.physicallyDown.delete(code);
  }

  private modifiers() {
    const isDown = (family: string) =>
      [...this.physicallyDown].some((code) => code.startsWith(family));
    return {
      shiftKey: isDown("Shift"),
      ctrlKey: isDown("Control"),
      altKey: isDown("Alt"),
      metaKey: isDown("Meta"),
    };
  }

  wheel(deltaMode: number, deltaX: number, deltaY: number, init: EventModifierInit = {}): Event {
    const event = new WheelEvent("wheel", { deltaMode, deltaX, deltaY, cancelable: true });
    for (const [name, value] of Object.entries(init)) defineValue(event, name, value);
    this.page.surface.dispatchEvent(event);
    return event;
  }

  takeControl(): ControlFromViewer[] {
    return this.control.splice(0);
  }

  takeKeys(): string[] {
    return this.takeControl().map((message) => {
      if (message.type === "key") return `${message.code} ${message.down ? "down" : "up"}`;
      return message.type;
    });
  }
}
