import type { RenderedPage } from "../src/render.tsx";

const SLOTS = { head: "{{head}}", body: "{{body}}" };

export const PAGES = {
  "index.html": "home",
  "download.html": "download",
  "404.html": "not-found",
} as const;

export type PageFile = keyof typeof PAGES;

export function isPageFile(name: string): name is PageFile {
  return Object.hasOwn(PAGES, name);
}

export function fillTemplate(template: string, page: RenderedPage): string {
  return template.replace(SLOTS.head, () => page.head).replace(SLOTS.body, () => page.body);
}
