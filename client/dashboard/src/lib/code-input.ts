import { groupCode, normalizeCode } from "@dididesk/protocol";

export type CodeEdit = { value: string; caret: number };

function significant(text: string): string {
  return normalizeCode(text).replace(/[^0-9A-Z]/g, "");
}

export function formatCodeInput(raw: string, caret: number): CodeEdit {
  const value = groupCode(significant(raw));
  const typedBeforeCaret = significant(raw.slice(0, caret)).length;
  const separators = Math.max(0, Math.ceil(typedBeforeCaret / 5) - 1);
  return { value, caret: typedBeforeCaret + separators };
}

export function codeProblem(value: string, length: number): string | null {
  const code = significant(value);
  if (code.length === 0) return "Enter the code.";
  if (code.includes("U")) return "Codes never contain the letter U. Check that character.";
  if (code.length < length) {
    const missing = length - code.length;
    return `The code is ${length} characters. ${missing} ${missing === 1 ? "is" : "are"} missing.`;
  }
  if (code.length > length) {
    return `The code is ${length} characters. This one has ${code.length}.`;
  }
  return null;
}
