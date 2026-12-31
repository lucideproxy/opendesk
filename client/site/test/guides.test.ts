import { afterAll, expect, test } from "bun:test";
import { existsSync } from "node:fs";
import { resolve } from "node:path";
import { Window } from "happy-dom";
import { readSiteConfig } from "../site.config.ts";
import { renderPage } from "../src/render.tsx";

const repository = resolve(import.meta.dirname, "../../..");
const site = readSiteConfig({}, false);
const window = new Window();
window.document.body.innerHTML = renderPage("home", site).body;
const links = [...window.document.querySelectorAll("a")].map((link) => link.href);

afterAll(() => window.happyDOM.close());

function endings(start: string): string[] {
  return links.filter((link) => link.startsWith(start)).map((link) => link.slice(start.length));
}

test("every link into the repository points at a file or folder that exists", () => {
  const paths = [
    ...endings(`${site.githubUrl}/blob/main/`),
    ...endings(`${site.githubUrl}/tree/main/`),
  ];
  expect(paths.length).toBeGreaterThan(3);
  for (const path of paths)
    expect(existsSync(resolve(repository, path.split("#")[0] ?? ""))).toBe(true);
});

test("repository section links point at headings in the linked guides", async () => {
  const sections = [
    ...endings(`${site.githubUrl}#`).map((anchor) => `README.md#${anchor}`),
    ...endings(`${site.githubUrl}/blob/main/`).filter((path) => path.includes("#")),
  ];
  expect(sections).toContain("docs/setup.md#hosted-on-cloudflare");
  for (const section of sections) {
    const [file = "", anchor = ""] = section.split("#");
    const guide = await Bun.file(resolve(repository, file)).text();
    const headings = [...guide.matchAll(/^#+ (.+)$/gm)].map(([, title = ""]) =>
      title.toLowerCase().replaceAll(" ", "-"),
    );
    expect(headings).toContain(anchor);
  }
});
