import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { withStereoSound } from "../../src/media/stereo-sound.ts";
import type { SoundState } from "../../src/media/sound.ts";
import { FakePeerConnection } from "./support/fake-peer.ts";
import { until } from "./support/until.ts";
import { setStage, type Viewer, type ViewOptions } from "./support/viewer.ts";

let stage: Awaited<ReturnType<typeof setStage>>;
beforeEach(async () => {
  stage = await setStage();
  stage.host.sharesSound = true;
});
afterEach(() => stage.strike());

const answer = (parameters: string) =>
  `m=audio 9 UDP/TLS/RTP/SAVPF 111\r\na=rtpmap:111 opus/48000/2\r\na=fmtp:111 ${parameters}\r\na=recvonly\r\n`;

const requests = () => stage.host.peer.control.control.filter(({ type }) => type === "sound");

async function listen(options?: ViewOptions): Promise<{ viewer: Viewer; changes: SoundState[] }> {
  const viewer = stage.view(options);
  const changes: SoundState[] = [];
  viewer.session.on("sound", (sound) => changes.push(sound));
  await viewer.reaches("connected");
  return { viewer, changes };
}

test("starts muted and asks for nothing", async () => {
  const { viewer, changes } = await listen();
  expect(viewer.session.sound).toEqual({ available: true, muted: true });
  expect(changes).toEqual([{ available: true, muted: true }]);
  expect(requests()).toEqual([]);
  expect(stage.page.sound.attempts).toBe(0);
  expect(stage.page.video.muted).toBe(true);
});

test("plays the sound apart from the video while it is on", async () => {
  const { viewer, changes } = await listen();
  viewer.session.setMuted(false);
  viewer.session.setMuted(false);
  expect(stage.page.sound.playing).toEqual([stage.host.peer.soundTrack]);
  expect(stage.page.video.srcObject).toMatchObject({ tracks: [{ kind: "video" }] });
  viewer.session.setMuted(true);
  expect(stage.page.sound.playing).toEqual([]);
  expect(requests()).toEqual([
    { type: "sound", on: true },
    { type: "sound", on: false },
  ]);
  expect(changes.slice(1)).toEqual([
    { available: true, muted: false },
    { available: true, muted: true },
  ]);
});

test("a host that shares no sound hears nothing about it", async () => {
  stage.host.sharesSound = false;
  const { viewer } = await listen();
  viewer.session.setMuted(false);
  expect(viewer.session.sound.available).toBe(false);
  expect(requests()).toEqual([]);
  expect(stage.page.sound.attempts).toBe(0);
});

test("a view-only viewer may listen", async () => {
  stage.host.permissions = ["view"];
  const { viewer } = await listen({ viewOnly: true });
  viewer.session.setMuted(false);
  expect(requests()).toEqual([{ type: "sound", on: true }]);
});

test("keeps playing after a reconnect, in the same element", async () => {
  const { viewer } = await listen();
  viewer.session.setMuted(false);
  const first = stage.host.peer;
  first.become("failed");
  await until(() => stage.host.peer !== first, "a new connection");
  await viewer.reaches("connected");
  expect(requests()).toEqual([{ type: "sound", on: true }]);
  expect(stage.page.sound.playing).toEqual([stage.host.peer.soundTrack]);
  expect(stage.page.sound.elements.size).toBe(1);
});

test("goes back to muted when the browser blocks the sound", async () => {
  stage.page.sound.start = () => Promise.reject(new Error("needs a gesture"));
  const { viewer } = await listen();
  viewer.session.setMuted(false);
  await until(() => viewer.errors.length > 0, "a warning");
  expect(viewer.errors.map(({ code }) => code)).toEqual(["sound-blocked"]);
  expect(viewer.session.sound).toEqual({ available: true, muted: true });
  expect(requests().at(-1)).toEqual({ type: "sound", on: false });
  expect(viewer.session.state.status).toBe("connected");
});

test("muting before the sound started is not a failure", async () => {
  const start = Promise.withResolvers<undefined>();
  stage.page.sound.start = async () => start.promise;
  const { viewer } = await listen();
  viewer.session.setMuted(false);
  viewer.session.setMuted(true);
  start.reject(new Error("interrupted"));
  await Bun.sleep(1);
  expect(viewer.errors).toEqual([]);
});

test("closing the session stops the sound for good", async () => {
  const { viewer } = await listen();
  viewer.session.setMuted(false);
  viewer.session.close();
  viewer.session.setMuted(true);
  viewer.session.setMuted(false);
  expect(stage.page.sound.playing).toEqual([]);
  expect(stage.page.sound.attempts).toBe(1);
  expect(viewer.session.sound.available).toBe(false);
});

test("a full control channel cannot keep sound and video alive after close", async () => {
  const { viewer } = await listen();
  viewer.session.setGamepad("xbox");
  viewer.session.setMuted(false);
  const peer = stage.host.peer;
  let sent = false;
  peer.control.send = () => {
    sent = true;
    throw new DOMException("channel full", "OperationError");
  };
  viewer.session.close();
  expect(sent).toBe(true);
  expect(viewer.session.state.status).toBe("closed");
  expect(stage.page.sound.playing).toEqual([]);
  expect(peer.connectionState).toBe("closed");
});

describe("stereo", () => {
  test("signs the browser answer if stereo negotiation is refused", async () => {
    FakePeerConnection.requireOriginalAnswer = true;
    await listen();
    const [sent] = stage.host.answers;
    expect(sent?.sdp).toContain("opus/48000/2");
    expect(sent?.sdp).not.toContain("stereo=1");
    expect(stage.host.peer.localDescription?.sdp).toBe(sent?.sdp);
  });

  test("is signed, applied and sent in the answer", async () => {
    await listen();
    const [sent] = stage.host.answers;
    expect(sent?.sdp).toContain("a=fmtp:111 minptime=10;useinbandfec=1;stereo=1\r\n");
    expect(stage.host.peer.localDescription?.sdp).toBe(sent?.sdp);
  });

  test("is asked for once", () => {
    expect(withStereoSound(answer("minptime=10"))).toBe(answer("minptime=10;stereo=1"));
    expect(withStereoSound(answer("sprop-stereo=1"))).toBe(answer("sprop-stereo=1;stereo=1"));
    for (const parameters of ["stereo=1", "maxplaybackrate=48000;stereo=1;useinbandfec=1"]) {
      expect(withStereoSound(answer(parameters))).toBe(answer(parameters));
    }
  });

  test("changes nothing without Opus", () => {
    const video =
      "m=video 9 UDP/TLS/RTP/SAVPF 111\r\na=rtpmap:111 H264/90000\r\na=fmtp:111 a=1\r\n";
    expect(withStereoSound(video)).toBe(video);
  });
});
