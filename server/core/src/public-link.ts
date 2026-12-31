const UNSAFE = /[\s\\\p{Cc}]/u;
const EMAIL_LINK = /^mailto:[^\s?@<>"]+@[^\s?@<>"]+$/i;
const ANY_ORIGIN = "https://desk.invalid";

export function isPublicLink(text: string): boolean {
  if (UNSAFE.test(text) || !URL.canParse(text, ANY_ORIGIN)) return false;
  const { protocol, origin, username, password } = new URL(text, ANY_ORIGIN);
  if (username || password) return false;
  if (text.startsWith("/")) return origin === ANY_ORIGIN;
  return /^https:\/\//i.test(text) && protocol === "https:";
}

export function isContactLink(text: string): boolean {
  return isPublicLink(text) || EMAIL_LINK.test(text);
}

export function resolveLink(text: string, publicOrigin: string): string {
  return new URL(text, publicOrigin).href;
}
