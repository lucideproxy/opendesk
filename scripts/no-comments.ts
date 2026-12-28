import { $ } from "bun";
import { parseSync } from "oxc-parser";

const ALLOWED_GO = [
  /^\/\/go:(build|embed|generate|linkname|nosplit|uintptrescapes)\b/,
  /^\/\/export \w/,
];
const SCRIPT = /\.(ts|tsx|js|jsx|mjs)$/;
const NATIVE = /\.(go|m|h|c)$/;
const SWIFT = /\.swift$/;
const SWIFT_TOKENS = /"""[\s\S]*?"""|#"[^\n]*?"#|"(?:\\.|[^"\\\n])*"|\/\/[^\n]*|\/\*[\s\S]*?\*\//g;
const SWIFT_TOOLS_VERSION = /^\/\/ swift-tools-version:/;

type Finding = { file: string; line: number; text: string };

function lineOf(source: string, offset: number): number {
  return source.slice(0, offset).split("\n").length;
}

function scanScript(file: string, source: string): Finding[] {
  return parseSync(file, source).comments.map((comment) => ({
    file,
    line: lineOf(source, comment.start),
    text: comment.value.trim(),
  }));
}

function scanNative(file: string, source: string): Finding[] {
  const tokens = /"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|`[^`]*`|\/\/[^\n]*|\/\*[\s\S]*?\*\//g;
  return [...source.matchAll(tokens)].flatMap((match) => {
    const text = match[0];
    if (!text.startsWith("//") && !text.startsWith("/*")) return [];
    if (file.endsWith(".go")) {
      if (ALLOWED_GO.some((pattern) => pattern.test(text))) return [];
      const rest = source.slice(match.index + text.length);
      if (text.startsWith("/*") && rest.startsWith('\nimport "C"'))
        return scanCgo(file, source, match.index, text);
    }
    return [{ file, line: lineOf(source, match.index), text }];
  });
}

function scanSwift(file: string, source: string): Finding[] {
  return [...source.matchAll(SWIFT_TOKENS)].flatMap(({ 0: text, index }) => {
    if (!text.startsWith("//") && !text.startsWith("/*")) return [];
    if (index === 0 && file.endsWith("Package.swift") && SWIFT_TOOLS_VERSION.test(text)) return [];
    return [{ file, line: lineOf(source, index), text }];
  });
}

function scan(file: string, source: string): Finding[] {
  if (SCRIPT.test(file)) return scanScript(file, source);
  return SWIFT.test(file) ? scanSwift(file, source) : scanNative(file, source);
}

function scanCgo(file: string, source: string, offset: number, block: string): Finding[] {
  const body = block.slice(2, -2);
  return [...body.matchAll(/(^|\s)\/\/[^\n]*/g)].map((match) => ({
    file,
    line: lineOf(source, offset + 2 + match.index),
    text: match[0].trim(),
  }));
}

const listed = await $`git ls-files --cached --others --exclude-standard`.quiet().text();
const files = listed
  .split("\n")
  .filter((file) => file && !file.endsWith("worker-configuration.d.ts"));
const findings: Finding[] = [];
for (const file of files) {
  if (![SCRIPT, NATIVE, SWIFT].some((pattern) => pattern.test(file))) continue;
  const handle = Bun.file(file);
  if (!(await handle.exists())) continue;
  findings.push(...scan(file, await handle.text()));
}
for (const { file, line, text } of findings)
  console.error(`${file}:${line} ${text.split("\n", 1).join("")}`);
if (findings.length > 0) {
  console.error(`${findings.length} comments found`);
  process.exit(1);
}
console.log("no comments");
