const OPUS = /^a=rtpmap:(\d+) opus\/48000\/2\r?$/im;

export function withStereoSound(sdp: string): string {
  const [, payloadType] = OPUS.exec(sdp) ?? [];
  if (payloadType === undefined) return sdp;
  const parameters = new RegExp(`^a=fmtp:${payloadType} [^\\r\\n]*`, "m");
  return sdp.replace(parameters, (line) => (/[ ;]stereo=/.test(line) ? line : `${line};stereo=1`));
}
