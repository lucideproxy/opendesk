import type { ControlFromViewer, GamepadPacket, PointerPacket } from "@opendesk/protocol";
import { generateSigningKey, randomId, signGrant, type SigningKey } from "@opendesk/grants";
import { openDevice } from "../../../src/device/index.ts";
import {
  connect,
  type GamepadMode,
  type GamepadReport,
  type KeyboardState,
  type Session,
  type SessionState,
  type SessionStats,
} from "../../../src/index.ts";
import { type Controls, fakeGamepad } from "../../fake-gamepad.ts";
import { FakeHost } from "./fake-host.ts";
import { createTestCursor, CURSOR } from "./test-picture.ts";

export type Snapshot = {
  state: SessionState;
  states: string[];
  errors: string[];
  stats: SessionStats | null;
  control: ControlFromViewer[];
  packets: PointerPacket[];
  gamepads: GamepadPacket[];
  gamepadReports: GamepadReport[];
  ends: string[];
  violations: string[];
  keyboard: KeyboardState[];
  answersVerified: number;
  video: { time: number; width: number; height: number; muted: boolean; color: number[] };
};

function find<Kind extends HTMLElement>(id: string, kind: new () => Kind): Kind {
  const element = document.getElementById(id);
  if (!(element instanceof kind)) throw new Error(`the page has no ${id}`);
  return element;
}

const video = find("video", HTMLVideoElement);
const surface = find("surface", HTMLDivElement);

class Harness {
  readonly openDevice = openDevice;
  vibrations = 0;
  private host: FakeHost | null = null;
  private session: Session | null = null;
  private viewerKey = "";
  private readonly states: string[] = [];
  private readonly errors: string[] = [];
  private readonly violations: string[] = [];
  private readonly keyboard: KeyboardState[] = [];
  private readonly gamepadReports: GamepadReport[] = [];
  private stats: SessionStats | null = null;

  constructor() {
    document.addEventListener("securitypolicyviolation", ({ violatedDirective }) => {
      this.violations.push(violatedDirective);
    });
    navigator.vibrate = () => {
      this.vibrations += 1;
      return true;
    };
  }

  async start(serverPath: string, permissions: ("view" | "control")[]): Promise<void> {
    const machineId = randomId();
    const issuer: SigningKey = await generateSigningKey();
    this.host = await FakeHost.start(machineId, () => this.viewerKey);
    this.session = connect({
      serverUrl: new URL(serverPath, location.href),
      machineId,
      hostKey: this.host.publicKey,
      video,
      input: surface,
      getGrant: ({ viewerKey }) => {
        this.viewerKey = viewerKey;
        return signGrant(issuer, { sub: "user", aud: machineId, vk: viewerKey, perm: permissions });
      },
    });
    this.session.on("state", ({ status }) => this.states.push(status));
    this.session.on("error", ({ code }) => this.errors.push(code));
    this.session.on("stats", (stats) => {
      this.stats = stats;
    });
    this.session.on("keyboard", (state) => this.keyboard.push(state));
    this.session.on("gamepad", (report) => this.gamepadReports.push(report));
  }

  get viewer(): Session {
    if (!this.session) throw new Error("the session has not started");
    return this.session;
  }

  onState(wanted: string, listener: () => void): void {
    this.session?.on("state", ({ status }) => {
      if (status === wanted) listener();
    });
  }

  showCursor({ width, height } = { width: 40, height: 48 }, displayWidth = 640): void {
    const image = createTestCursor(width, height);
    this.host?.tell({ type: "cursor-shape", id: 1, ...CURSOR, image });
    this.host?.tell({ type: "cursor", mode: "shape", id: 1, displayWidth });
  }

  setCursorMode(mode: "hidden" | "video"): void {
    this.host?.tell({ type: "cursor", mode });
  }

  moveCursor(x: number, y: number): void {
    this.host?.moveCursor(x, y);
  }

  setGamepad(mode: GamepadMode | null): void {
    this.session?.setGamepad(mode);
  }

  holdController(controls: Controls | null): void {
    navigator.getGamepads = () => [controls && fakeGamepad(controls)];
  }

  dropPeer(): void {
    this.host?.dropPeer();
  }

  forgetInput(): void {
    this.host?.forgetInput();
  }

  close(): void {
    this.session?.close();
  }

  read(): Snapshot {
    const { host, session } = this;
    if (!host || !session) throw new Error("the session has not started");
    return {
      state: session.state,
      states: this.states,
      errors: this.errors,
      stats: this.stats,
      control: host.control,
      packets: host.packets,
      gamepads: host.gamepads,
      gamepadReports: this.gamepadReports,
      ends: host.ends,
      violations: this.violations,
      keyboard: this.keyboard,
      answersVerified: host.answersVerified,
      video: {
        time: video.currentTime,
        width: video.videoWidth,
        height: video.videoHeight,
        muted: video.muted,
        color: this.readColor(),
      },
    };
  }

  private readColor(): number[] {
    const canvas = document.createElement("canvas");
    canvas.width = 1;
    canvas.height = 1;
    const context = canvas.getContext("2d");
    if (!context || video.videoWidth === 0) return [];
    context.drawImage(video, 0, video.videoHeight / 2, 1, 1, 0, 0, 1, 1);
    return [...context.getImageData(0, 0, 1, 1).data];
  }
}

declare global {
  interface Window {
    harness: Harness;
  }
}

window.harness = new Harness();
