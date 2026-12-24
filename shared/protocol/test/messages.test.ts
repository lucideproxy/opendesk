import { describe, expect, test } from "bun:test";
import control from "../../fixtures/control.json";
import signaling from "../../fixtures/signaling.json";
import {
  ControlFromHost,
  ControlFromViewer,
  FromViewer,
  MAX_MESSAGE_BYTES,
  parseMessage,
  readSignalingToken,
  signalingProtocols,
  ToHost,
  ToViewer,
} from "../src/index.ts";

describe("signaling fixtures", () => {
  test("valid messages survive a round trip", () => {
    for (const message of signaling.toHost) {
      expect(parseMessage(ToHost, JSON.stringify(message))).toEqual(message as never);
    }
    for (const message of signaling.toViewer) {
      expect(parseMessage(ToViewer, JSON.stringify(message))).toEqual(message as never);
    }
  });

  for (const item of signaling.invalid) {
    test(`rejects ${item.name}`, () => {
      const schema = item.to === "host" ? ToHost : ToViewer;
      expect(parseMessage(schema, JSON.stringify(item.message))).toBeNull();
    });
  }

  test("a viewer can't claim to be a signed-in browser or bring its own ICE servers", () => {
    const forwarded = signaling.toHost.find((message) => "browser" in message);
    const { browser, iceServers, ...request } = forwarded as Record<string, unknown>;
    expect(browser).toBeDefined();
    expect(iceServers).toBeDefined();
    expect(parseMessage(FromViewer, JSON.stringify(forwarded))).toEqual(request as never);
  });

  test("rejects broken and oversized text", () => {
    expect(parseMessage(ToHost, "{")).toBeNull();
    expect(parseMessage(ToHost, `"${"x".repeat(MAX_MESSAGE_BYTES)}"`)).toBeNull();
  });
});

describe("control fixtures", () => {
  test("valid messages parse", () => {
    for (const message of control.fromViewer) {
      expect(parseMessage(ControlFromViewer, JSON.stringify(message))).toEqual(message as never);
    }
    for (const message of control.fromHost) {
      expect(parseMessage(ControlFromHost, JSON.stringify(message))).toEqual(message as never);
    }
  });

  test("invalid messages are rejected", () => {
    for (const message of control.invalidFromViewer) {
      expect(parseMessage(ControlFromViewer, JSON.stringify(message))).toBeNull();
    }
    for (const message of control.invalidFromHost) {
      expect(parseMessage(ControlFromHost, JSON.stringify(message))).toBeNull();
    }
  });
});

test("signaling tokens travel in the subprotocol header", () => {
  expect(readSignalingToken(signalingProtocols("a.b.c").join(", "))).toBe("a.b.c");
  expect(readSignalingToken("auth.a.b.c")).toBeNull();
  expect(readSignalingToken(null)).toBeNull();
});
