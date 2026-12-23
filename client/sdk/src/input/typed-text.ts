import { MAX_TEXT_LENGTH } from "@dididesk/protocol";

const SYMBOLS: Record<string, string> = {
  Backquote: "`~",
  Digit1: "1!",
  Digit2: "2@",
  Digit3: "3#",
  Digit4: "4$",
  Digit5: "5%",
  Digit6: "6^",
  Digit7: "7&",
  Digit8: "8*",
  Digit9: "9(",
  Digit0: "0)",
  Minus: "-_",
  Equal: "=+",
  BracketLeft: "[{",
  BracketRight: "]}",
  Backslash: "\\|",
  Semicolon: ";:",
  Quote: "'\"",
  Comma: ",<",
  Period: ".>",
  Slash: "/?",
};

export type KeyStroke = { code: string; isShifted: boolean };

export function keyFor(character: string): KeyStroke | null {
  if (character === " ") return { code: "Space", isShifted: false };
  if (/^[a-z]$/i.test(character)) {
    const upper = character.toUpperCase();
    return { code: `Key${upper}`, isShifted: character === upper };
  }
  if (character.length !== 1) return null;
  for (const [code, symbols] of Object.entries(SYMBOLS)) {
    const place = symbols.indexOf(character);
    if (place >= 0) return { code, isShifted: place === 1 };
  }
  return null;
}

export function splitCharacters(text: string): string[] {
  return Array.from(new Intl.Segmenter().segment(text), ({ segment }) => segment);
}

export type TextChange = { kept: number; removed: number; added: string };

export function compareText(before: string, after: string): TextChange {
  const old = splitCharacters(before);
  const current = splitCharacters(after);
  let kept = 0;
  while (kept < old.length && old[kept] === current[kept]) kept += 1;
  return { kept, removed: old.length - kept, added: current.slice(kept).join("") };
}

export function textMessages(text: string): string[] {
  const messages: string[] = [];
  let message = "";
  for (const character of text.toWellFormed().replace(/\p{Cc}/gu, "")) {
    if (message.length + character.length > MAX_TEXT_LENGTH) {
      messages.push(message);
      message = "";
    }
    message += character;
  }
  return message ? [...messages, message] : messages;
}
