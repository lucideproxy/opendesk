import type { VideoRequest } from "@dididesk/protocol";
import { DidideskError } from "../errors.ts";

type Codec = VideoRequest["codecs"][number];

const BASELINE_PROFILE = 0x42;
const HIGH_PROFILE = 0x64;
const CONSTRAINT_SET_1 = 0x40;

function readParameters(line: string): Map<string, string> {
  return new Map(
    line.split(";").map((pair): [string, string] => {
      const [name = "", value = ""] = pair.trim().split("=");
      return [name.toLowerCase(), value.toLowerCase()];
    }),
  );
}

function classify({ mimeType, sdpFmtpLine }: RTCRtpCodec): Codec | null {
  if (mimeType.toLowerCase() !== "video/h264") return null;
  const parameters = readParameters(sdpFmtpLine ?? "");
  if (parameters.get("packetization-mode") !== "1") return null;
  const profile = Number.parseInt(parameters.get("profile-level-id") ?? "", 16);
  const profileId = profile >> 16;
  if (profileId === HIGH_PROFILE) return "h264-high";
  const isConstrained = ((profile >> 8) & CONSTRAINT_SET_1) !== 0;
  return profileId === BASELINE_PROFILE && isConstrained ? "h264-baseline" : null;
}

export function supportedCodecs(): Codec[] {
  const available = RTCRtpReceiver.getCapabilities("video")?.codecs.map(classify) ?? [];
  const codecs = (["h264-high", "h264-baseline"] as const).filter((codec) =>
    available.includes(codec),
  );
  if (codecs.length === 0) {
    throw new DidideskError("unsupported-codec", "This browser cannot decode H.264 over WebRTC");
  }
  return codecs;
}
