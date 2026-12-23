import { afterEach, beforeEach, expect, test } from "bun:test";
import { generateSigningKey } from "@dididesk/grants";
import type { FakeHost, Request } from "./support/fake-host.ts";
import { FakePeerConnection } from "./support/fake-peer.ts";
import { setStage } from "./support/viewer.ts";

let stage: Awaited<ReturnType<typeof setStage>>;
beforeEach(async () => {
  stage = await setStage();
});
afterEach(() => stage.strike());

type Offer = Awaited<ReturnType<FakeHost["signedOffer"]>>;

const attacks: { name: string; forge: (host: FakeHost, request: Request) => Promise<Offer> }[] = [
  {
    name: "a swapped fingerprint",
    forge: async (host, request) => {
      const offer = await host.signedOffer(request);
      return { ...offer, sdp: offer.sdp.replace("HOST", "MITM") };
    },
  },
  {
    name: "an offer signed by another key",
    forge: async (host, request) => host.signedOffer(request, await generateSigningKey()),
  },
  {
    name: "an offer replayed from another attempt",
    forge: async (host, request) => {
      const replayed = await host.signedOffer({ ...request, attempt: 7 });
      return { ...replayed, attempt: request.attempt };
    },
  },
  {
    name: "an offer for another challenge",
    forge: (host, request) => host.signedOffer({ ...request, challenge: host.challenge }),
  },
];

for (const { name, forge } of attacks) {
  test(`refuses ${name} before applying it`, async () => {
    const { host, view } = stage;
    host.handle = async (request, socket) => {
      host.sendIce(request, socket);
      socket.deliver(await forge(host, request));
    };
    const viewer = view();
    expect(await viewer.reaches("closed")).toEqual({ status: "closed", reason: "tampered" });
    expect(viewer.errors.map(({ code }) => code)).toEqual(["tampered"]);
    expect(host.requests).toHaveLength(1);
    expect(host.answers).toEqual([]);
    expect(host.ends).toMatchObject([{ code: "tampered" }]);
    expect(FakePeerConnection.created).toHaveLength(1);
    expect(host.peer.remoteDescription).toBeNull();
    expect(host.peer.connectionState).toBe("closed");
  });
}

test("never reconnects after tampering, even once it was connected", async () => {
  const { host, view } = stage;
  const viewer = view();
  await viewer.reaches("connected");
  host.handle = async (request, socket) => {
    host.sendIce(request, socket);
    socket.deliver(await host.signedOffer(request, await generateSigningKey()));
  };
  host.peer.become("failed");
  const { reason } = await viewer.reaches("closed");
  expect(reason).toBe("tampered");
  expect(host.requests).toHaveLength(2);
});

test("closes as tampered when the host rejects the answer signature", async () => {
  const { host, view } = stage;
  host.handle = ({ sessionId, attempt }, socket) =>
    socket.deliver({ type: "session.end", sessionId, attempt, code: "tampered" });
  const { reason } = await view().reaches("closed");
  expect(reason).toBe("tampered");
});
