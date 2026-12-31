import { expect, test } from "bun:test";
import { isRelayed } from "../../src/stats/report.ts";
import { setStage } from "./support/viewer.ts";

function report(local: Record<string, unknown>, remote: Record<string, unknown> = {}) {
  const entries = [
    { id: "transport", type: "transport", selectedCandidatePairId: "current" },
    {
      id: "old",
      type: "candidate-pair",
      localCandidateId: "unused",
      nominated: true,
      state: "succeeded",
    },
    { id: "unused", type: "local-candidate", candidateType: "relay" },
    {
      id: "current",
      type: "candidate-pair",
      localCandidateId: "viewer",
      remoteCandidateId: "host",
    },
    { id: "viewer", type: "local-candidate", ...local },
    { id: "host", type: "remote-candidate", ...remote },
  ];
  return new Map<string, Record<string, unknown>>(entries.map((entry) => [entry.id, entry]));
}

test("identifies a TURN-backed peer reflexive candidate on the selected path", async () => {
  const { host, view, strike } = await setStage();
  try {
    host.handle = async (request, socket) => {
      host.sendIce(request, socket);
      host.peer.stats = report({
        candidateType: "prflx",
        url: "turn:relay.example:3478?transport=udp",
      });
      socket.deliver(await host.signedOffer(request));
    };
    expect(await view().reaches("connected")).toMatchObject({ route: "cloudflare", relayed: true });
  } finally {
    strike();
  }
});

test("detects TURN over TLS and relay protocol evidence on the selected pair", () => {
  const tls = report({ candidateType: "prflx", url: "turns:relay.example:5349" });
  const udp = report({ candidateType: "prflx", relayProtocol: "udp" });
  expect(isRelayed(tls as RTCStatsReport)).toBe(true);
  expect(isRelayed(udp as RTCStatsReport)).toBe(true);
});

test("a peer reflexive path can be direct even when another pair used TURN", () => {
  const direct = report(
    { candidateType: "prflx", url: "stun:server.example" },
    { candidateType: "prflx" },
  );
  const mapped = report({ candidateType: "srflx", url: "turn:server.example" });
  expect(isRelayed(direct as RTCStatsReport)).toBe(false);
  expect(isRelayed(mapped as RTCStatsReport)).toBe(false);
});

test("prefers the selected pair over an earlier nomination without transport stats", () => {
  const stats = report({ candidateType: "host" });
  stats.delete("transport");
  stats.set("current", {
    id: "current",
    type: "candidate-pair",
    localCandidateId: "viewer",
    selected: true,
  });
  expect(isRelayed(stats as RTCStatsReport)).toBe(false);
  stats.delete("current");
  expect(isRelayed(stats as RTCStatsReport)).toBe(true);
});
