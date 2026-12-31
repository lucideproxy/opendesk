import { element } from "./element.ts";
import { enableSearch } from "./search.ts";

function copyButton(button: HTMLButtonElement, content: string) {
  const label = element("span", "", button);
  const original = label.textContent;
  let timeout: number;
  button.hidden = false;
  async function copy() {
    try {
      await navigator.clipboard.writeText(content);
      label.textContent = "Copied";
    } catch {
      label.textContent = "Copy failed";
    }
    window.clearTimeout(timeout);
    timeout = window.setTimeout(() => {
      label.textContent = original;
    }, 2000);
  }
  button.addEventListener("click", () => {
    void copy();
  });
}

if ("clipboard" in navigator) {
  const source = element("template", "#source");
  copyButton(element("button", "#copy-page"), source.content.textContent);
  const template = element("template", "#copy-control");
  for (const block of document.querySelectorAll("pre")) {
    const button = element("button", "", template.content).cloneNode(true) as HTMLButtonElement;
    copyButton(button, block.textContent);
    const wrapper = document.createElement("div");
    wrapper.className = "snippet";
    block.before(wrapper);
    wrapper.append(block, button);
  }
}

const links = Array.from(document.querySelectorAll<HTMLAnchorElement>(".outline nav a"));
const headings = links.map((link) =>
  document.getElementById(decodeURIComponent(link.hash.slice(1))),
);
let current: HTMLAnchorElement | undefined;
function highlight() {
  const active = headings.findLastIndex(
    (heading) => heading && heading.getBoundingClientRect().top <= 120,
  );
  const next = links[active];
  if (current === next) return;
  current?.removeAttribute("aria-current");
  current = next;
  current?.setAttribute("aria-current", "location");
}
window.addEventListener("scroll", highlight, { passive: true });
highlight();
enableSearch(element("dialog", "#doc-search"), element("button", ".open-search"));
