import { generateSigningKey, type SigningKey } from "@opendesk/grants";
import type { ControlFromHost, NoticeCode, Route } from "@opendesk/protocol";
import { Connection, type OpenConnection } from "../connection/connection.ts";
import { GrantSource } from "../connection/grant-source.ts";
import { CursorState } from "../cursor/cursor-state.ts";
import { delay } from "../delay.ts";
import { Emitter } from "../emitter.ts";
import { OpenDeskError, toOpenDeskError } from "../errors.ts";
import type { GamepadMode, GamepadReport } from "../gamepad/gamepad-capture.ts";
import type { Size } from "../input/content-box.ts";
import type { KeyboardState, ModifierKey } from "../input/screen-keyboard.ts";
import { claimSurface } from "../input/surface-claim.ts";
import { supportedCodecs } from "../media/codecs.ts";
import { Playback } from "../media/playback.ts";
import {
  type ResolvedSettings,
  resolveSettings,
  type StreamSettings,
  toSettingsMessage,
  toVideoRequest,
} from "../media/settings.ts";
import { Sound, type SoundState } from "../media/sound.ts";
import { DataMeter, type DataUsage } from "../stats/data-meter.ts";
import { isRelayed } from "../stats/report.ts";
import type { SessionStats } from "../stats/stats-monitor.ts";
import { retryDelay, type Timing } from "../timing.ts";
import { LiveView } from "./live-view.ts";
import type { ConnectOptions } from "./options.ts";
import { endCodeFor, isExpectedEnding, isFinal } from "./retry-policy.ts";
import { closedBy, type ClosedState, type SessionState } from "./state.ts";
import { ViewportReporter } from "./viewport-reporter.ts";

export type SessionEvents = {
  state: SessionState;
  stats: SessionStats;
  display: Size;
  notice: { code: NoticeCode };
  keyboard: KeyboardState;
  gamepad: GamepadReport;
  sound: SoundState;
  error: OpenDeskError;
};

type Credentials = { sessionKey: SigningKey; grants: GrantSource };

export class ViewerSession {
  private readonly events = new Emitter<SessionEvents>();
  private readonly lifetime = new AbortController();
  private readonly meter = new DataMeter();
  private readonly playback: Playback;
  private readonly audio: Sound;
  private readonly viewport: ViewportReporter | null;
  private settings: ResolvedSettings;
  private current: SessionState = { status: "connecting", route: null };
  private connection: Connection | null = null;
  private live: LiveView | null = null;
  private releaseSurface: (() => void) | null = null;
  private peerChannels: OpenConnection["peer"]["channels"] | null = null;
  private display: Size | null = null;
  private gamepadMode: GamepadMode | null = null;
  private retry = 0;
  private lastDrop: Route | null = null;
  private unstable: Route | null = null;
  private hasConnected = false;

  constructor(
    private readonly options: ConnectOptions,
    private readonly timing: Timing,
  ) {
    this.settings = resolveSettings(options.settings);
    this.playback = new Playback(options.video, (error) => this.events.emit("error", error));
    this.audio = new Sound({
      document: options.video.ownerDocument,
      send: (message) => this.peerChannels?.sendControl(message),
      changed: (state) => this.events.emit("sound", state),
      report: (error) => this.events.emit("error", error),
    });
    this.viewport = options.viewOnly
      ? null
      : new ViewportReporter({
          video: options.video,
          input: options.input,
          isPaused: () => this.live?.keyboard?.isOpen ?? false,
          send: (message) => this.peerChannels?.sendControl(message),
        });
    const view = options.video.ownerDocument.defaultView;
    view?.addEventListener("pagehide", () => this.close(), { signal: this.lifetime.signal });
    this.run().catch((error: unknown) => this.finish(toOpenDeskError(error)));
  }

  get state(): SessionState {
    return this.current;
  }

  get sound(): SoundState {
    return this.audio.state;
  }

  on<Name extends keyof SessionEvents>(
    name: Name,
    listener: (value: SessionEvents[Name]) => void,
  ): () => void {
    return this.events.on(name, listener);
  }

  updateSettings(settings: StreamSettings): void {
    this.settings = resolveSettings(settings, this.settings);
    this.peerChannels?.sendControl(toSettingsMessage(this.settings));
  }

  setMuted(muted: boolean): void {
    if (!this.isClosed()) this.audio.setMuted(muted);
  }

  openKeyboard(): void {
    this.live?.keyboard?.open();
  }

  closeKeyboard(): void {
    this.live?.keyboard?.close();
  }

  pressKey(code: string): void {
    this.live?.keyboard?.press(code);
  }

  toggleModifier(modifier: ModifierKey): void {
    this.live?.keyboard?.toggleModifier(modifier);
  }

  setGamepad(mode: GamepadMode | null): void {
    this.gamepadMode = mode;
    this.live?.setGamepad(mode);
  }

  async readDataUsage(): Promise<DataUsage | null> {
    await this.connection?.readStats().catch(() => null);
    await this.meter.settled();
    return this.meter.usage;
  }

  close(): void {
    this.shutDown({ status: "closed", reason: "viewer-left" });
  }

  private async run(): Promise<void> {
    const credentials = await this.createCredentials();
    while (!this.isClosed()) {
      const failure = await this.connectOnce(credentials);
      if (this.isClosed()) return;
      const delayMs = retryDelay(this.timing.retryDelaysMs, this.retry);
      if (!this.hasConnected || isFinal(failure.code) || delayMs === null) {
        this.finish(failure);
        return;
      }
      this.connection?.end(endCodeFor(failure.code));
      credentials.grants.discard();
      this.retry += 1;
      this.enter({ status: "reconnecting", route: null, retry: this.retry });
      this.events.emit("error", failure);
      await delay(delayMs, this.lifetime.signal);
    }
  }

  private async createCredentials(): Promise<Credentials> {
    const { getGrant, machineId } = this.options;
    try {
      const sessionKey = await generateSigningKey();
      const grants = new GrantSource({
        getGrant,
        machineId,
        viewerKey: sessionKey.publicKey,
        timeoutMs: this.timing.grantTimeoutMs,
        signal: this.lifetime.signal,
      });
      return { sessionKey, grants };
    } catch (cause) {
      throw new OpenDeskError("unsupported-browser", "This browser cannot create Ed25519 keys", {
        cause,
      });
    }
  }

  private async connectOnce({ sessionKey, grants }: Credentials): Promise<OpenDeskError> {
    const { serverUrl, machineId, hostKey, routes } = this.options;
    const cursor = new CursorState();
    try {
      const connection = new Connection({
        serverUrl,
        machineId,
        hostKey,
        sessionKey,
        grants,
        routes,
        unstable: this.unstable,
        video: toVideoRequest(this.settings, supportedCodecs()),
        timing: this.timing,
        meter: this.meter,
        handlers: {
          channelOpened: (channels) => this.useChannels(channels),
          control: (message) => {
            cursor.receive(message);
            this.receive(message);
          },
          pointer: (packet) => cursor.move(packet),
        },
      });
      this.connection = connection;
      const opened = await connection.open((route) => this.enterRoute(route));
      return await this.watch(opened, cursor);
    } catch (error) {
      return toOpenDeskError(error);
    }
  }

  private async watch(opened: OpenConnection, cursor: CursorState): Promise<OpenDeskError> {
    const { peer, route } = opened;
    const canControl = opened.canControl && !this.options.viewOnly;
    const report = await peer.readStats();
    if (this.isClosed()) return toOpenDeskError(await peer.ended());
    const connectedAt = Date.now();
    this.hasConnected = true;
    this.holdSurface(canControl);
    if (peer.receiver) this.playback.show(peer.receiver);
    if (peer.sound) this.audio.attach(peer.sound);
    const live = new LiveView({
      connection: { ...opened, canControl },
      cursor,
      video: this.options.video,
      input: this.options.input,
      display: () => this.display,
      statsIntervalMs: this.timing.statsIntervalMs,
      meter: this.meter,
      emitStats: (stats) => this.publish(stats),
      keyboardChanged: (state) => {
        this.events.emit("keyboard", state);
        this.viewport?.reportSoon();
      },
      gamepadChanged: (change) => this.events.emit("gamepad", change),
      report: (error) => this.events.emit("error", toOpenDeskError(error)),
    });
    this.live = live;
    const relayed = report !== null && isRelayed(report);
    this.enter({ status: "connected", route, relayed, canControl });
    live.setGamepad(this.gamepadMode);
    const failure = await peer.ended();
    this.leaveLive();
    if (peer.activeUntil - connectedAt >= this.timing.stableAfterMs) {
      this.retry = 0;
      this.lastDrop = this.unstable = null;
    } else if (peer.dropped) {
      this.unstable = this.lastDrop === route ? route : null;
      this.lastDrop = route;
    }
    return toOpenDeskError(failure);
  }

  private holdSurface(canControl: boolean): void {
    const { input } = this.options;
    if (canControl && input) {
      this.releaseSurface ??= claimSurface(input);
      return;
    }
    this.releaseSurface?.();
    this.releaseSurface = null;
  }

  private useChannels(channels: OpenConnection["peer"]["channels"]): void {
    this.peerChannels = channels;
    channels.sendControl(toSettingsMessage(this.settings));
    this.audio.announce();
    this.viewport?.startOver();
  }

  private receive(message: ControlFromHost): void {
    this.live?.receive(message);
    if (message.type === "notice") this.events.emit("notice", { code: message.code });
    if (message.type !== "display") return;
    this.display = { width: message.width, height: message.height };
    this.events.emit("display", this.display);
  }

  private publish(stats: SessionStats): void {
    if (this.current.status === "connected" && this.current.relayed !== stats.relayed) {
      this.enter({ ...this.current, relayed: stats.relayed });
    }
    this.events.emit("stats", stats);
  }

  private enterRoute(route: Route): void {
    this.enter(
      this.hasConnected
        ? { status: "reconnecting", route, retry: this.retry }
        : { status: "connecting", route },
    );
  }

  private enter(state: SessionState): void {
    if (this.isClosed()) return;
    this.current = state;
    this.events.emit("state", state);
  }

  private leaveLive(): void {
    const live = this.live;
    this.live = null;
    try {
      live?.dispose();
    } finally {
      this.peerChannels = null;
      this.audio.detach();
    }
  }

  private finish(failure: OpenDeskError): void {
    this.shutDown(closedBy(failure), failure);
  }

  private shutDown(state: ClosedState, failure?: OpenDeskError): void {
    if (this.isClosed()) return;
    this.leaveLive();
    this.viewport?.dispose();
    this.holdSurface(false);
    this.lifetime.abort();
    this.connection?.end(failure ? endCodeFor(failure.code) : "viewer-left");
    this.playback.dispose();
    this.current = state;
    this.events.emit("state", state);
    if (failure && !isExpectedEnding(failure.code)) this.events.emit("error", failure);
    this.events.clear();
  }

  private isClosed(): boolean {
    return this.lifetime.signal.aborted;
  }
}
