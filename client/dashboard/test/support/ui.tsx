import { act, type ReactNode, StrictMode } from "react";
import { createRoot, type Root } from "react-dom/client";

let root: Root | null = null;

export function settle(work: () => void = () => undefined): Promise<void> {
  return act(async () => {
    work();
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

export async function render(node: ReactNode): Promise<void> {
  if (!root) {
    const host = document.createElement("div");
    document.body.append(host);
    root = createRoot(host);
  }
  const current = root;
  await settle(() => current.render(<StrictMode>{node}</StrictMode>));
}

export async function cleanup(): Promise<void> {
  const current = root;
  root = null;
  if (current) await settle(() => current.unmount());
  document.body.replaceChildren();
}

export function text(): string {
  return document.body.textContent;
}

export async function until(condition: () => boolean, description: string): Promise<void> {
  for (let attempt = 0; attempt < 200; attempt += 1) {
    if (condition()) return;
    await settle();
  }
  throw new Error(`timed out waiting for ${description}. Page says: ${text()}`);
}

export async function see(content: string): Promise<void> {
  await until(() => text().includes(content), `"${content}"`);
}

function accessibleName(element: Element): string {
  return element.getAttribute("aria-label") ?? element.textContent;
}

export function find(selector: string, name: string): HTMLElement {
  const match = [...document.querySelectorAll<HTMLElement>(selector)].find(
    (element) => accessibleName(element) === name,
  );
  if (!match) throw new Error(`no ${selector} named "${name}". Page says: ${text()}`);
  return match;
}

export function button(name: string): HTMLButtonElement {
  return find("button", name) as HTMLButtonElement;
}

export function field(label: string): HTMLInputElement {
  const element = [...document.querySelectorAll("label")].find(
    (entry) => entry.textContent === label,
  );
  const input = element ? document.getElementById(element.htmlFor) : null;
  if (!input) throw new Error(`no field labelled "${label}"`);
  return input as HTMLInputElement;
}

export async function click(element: HTMLElement): Promise<void> {
  await settle(() => element.click());
}

export async function pointerClick(element: HTMLElement): Promise<void> {
  await settle(() => {
    element.focus();
    element.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, detail: 1 }));
  });
}

export function press(element: HTMLElement, key: string): void {
  element.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
}

export async function type(input: HTMLInputElement, value: string): Promise<void> {
  const prototype = Object.getPrototypeOf(input) as object;
  await settle(() => {
    Reflect.set(prototype, "value", value, input);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

export async function choose(menu: string, item: string): Promise<void> {
  await click(button(menu));
  await until(() => document.querySelector('[role="menu"]') !== null, `the menu "${menu}"`);
  await click(find('[role="menuitem"]', item));
}
