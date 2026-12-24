import { randomChallenge, randomId, toBase64Url } from "@opendesk/grants";
import type {
  ForwardedSessionRequest,
  Route,
  SessionAnswer,
  SessionOffer,
  SessionRequest,
} from "@opendesk/protocol";
import type * as v from "valibot";

const SDP = "v=0\r\no=- 1 2 IN IP4 127.0.0.1\r\ns=B\u00fcro \u2713\r\na=fingerprint:sha-256 AA\r\n";

function randomSignature(): string {
  return toBase64Url(crypto.getRandomValues(new Uint8Array(64)));
}

export function sessionRequest(
  grant: string,
  route: Route,
  changes: Partial<v.InferOutput<typeof ForwardedSessionRequest>> = {},
): v.InferOutput<typeof SessionRequest> {
  return {
    type: "session.request",
    sessionId: randomId(),
    attempt: 1,
    route,
    grant,
    challenge: randomChallenge(),
    video: {
      codecs: ["h264-high"],
      maxWidth: 1920,
      maxHeight: 1080,
      maxFps: 60,
      cursor: "local",
    },
    ...changes,
  };
}

export function sessionOffer(sessionId: string, attempt = 1): v.InferOutput<typeof SessionOffer> {
  const signature = randomSignature();
  const challenge = randomChallenge();
  return { type: "session.offer", sessionId, attempt, sdp: SDP, challenge, signature };
}

export function sessionAnswer(sessionId: string, attempt = 1): v.InferOutput<typeof SessionAnswer> {
  const signature = randomSignature();
  return { type: "session.answer", sessionId, attempt, sdp: SDP, signature };
}
