export function element<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  selector = "",
  root: ParentNode = document,
): HTMLElementTagNameMap[K] {
  const found = root.querySelector<HTMLElementTagNameMap[K]>(tag + selector);
  if (!found) throw new Error("Missing documentation control " + tag + selector);
  return found;
}
