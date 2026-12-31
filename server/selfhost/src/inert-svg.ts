const ACTIVE_CONTENT = [
  /<!(?:DOCTYPE[^>]*\[|ENTITY)/i,
  /<(?:[\w-]+:)?(?:script|foreignObject|iframe|handler)\b/i,
  /\son\w+\s*=/i,
  /javascript:/i,
];
const OUTSIDE_REFERENCES = [
  /\b(?:href|src)\s*=\s*(?:"(?!\s*(?:#|data:image\/))|'(?!\s*(?:#|data:image\/)))/i,
  /url\(\s*["']?\s*(?!["']|#|data:|\s)/i,
  /@import/i,
  /<\?xml-stylesheet/i,
];

function decode(bytes: Uint8Array): string {
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch (error) {
    throw new Error("the SVG is not UTF-8 text", { cause: error });
  }
}

export function requireInertSvg(bytes: Uint8Array): void {
  const text = decode(bytes);
  if (!/<svg[\s>]/i.test(text)) throw new Error("the contents don't match the file type");
  if (ACTIVE_CONTENT.some((pattern) => pattern.test(text))) {
    throw new Error("the SVG contains scripts or other active content");
  }
  if (OUTSIDE_REFERENCES.some((pattern) => pattern.test(text))) {
    throw new Error("the SVG loads something from outside the file");
  }
}
