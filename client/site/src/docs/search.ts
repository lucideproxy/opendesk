import { element } from "./element.ts";
import type { SearchEntry } from "../../prerender/guides.ts";

export function findSections(entries: SearchEntry[], query: string) {
  const input = query.toLowerCase().trim();
  if (!input) return entries.filter((item) => !item.url.includes("#"));
  const words = input.split(/\s+/).slice(0, 10);
  return entries
    .map((item) => {
      const title = item.title.toLowerCase();
      const section = item.section.toLowerCase();
      const text = item.text.toLowerCase();
      let score = title.includes(input) ? 12 : 0;
      for (const word of words) {
        if (title.includes(word)) score += 6;
        else if (section.includes(word)) score += 3;
        else if (text.includes(word)) score++;
        else return { item, score: 0 };
      }
      return { item, score };
    })
    .filter((hit) => hit.score > 0)
    .toSorted((a, b) => b.score - a.score)
    .map((hit) => hit.item);
}

export function enableSearch(dialog: HTMLDialogElement, button: HTMLButtonElement) {
  const input = element("input", "", dialog);
  const results = element("div", "#matches", dialog);
  const status = element("p", "", dialog);
  let entries: SearchEntry[] | undefined;
  let pending = false;
  function update() {
    if (!entries) return;
    const matches = findSections(entries, input.value);
    status.textContent = !input.value.trim()
      ? "Browse guides"
      : matches.length
        ? String(matches.length) + " matching sections"
        : "No matches. Try a different term.";
    results.replaceChildren(
      ...matches.map(({ title, section, url }) => {
        const link = document.createElement("a");
        const label = document.createElement("small");
        label.textContent = section;
        link.textContent = title;
        link.href = url;
        link.append(label);
        link.addEventListener("click", () => dialog.close());
        return link;
      }),
    );
    results.scrollTop = 0;
  }

  async function open() {
    input.value = "";
    dialog.showModal();
    input.focus();
    if (entries) {
      update();
      return;
    }
    if (pending) return;
    pending = true;
    status.textContent = "Loading guides…";
    try {
      const response = await fetch("/docs/search.json");
      if (!response.ok) throw new Error("Guide index unavailable");
      entries = (await response.json()) as SearchEntry[];
      update();
    } catch {
      status.textContent = "Search is unavailable. Close this window to browse the guides.";
    } finally {
      pending = false;
    }
  }

  button.hidden = false;
  if (!/Mac|iPhone|iPad/.test(navigator.platform))
    element("kbd", "", button).textContent = "Ctrl K";
  button.addEventListener("click", () => {
    void open();
  });
  document.addEventListener("keydown", (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
      event.preventDefault();
      if (dialog.open) dialog.close();
      else void open();
    }
  });
  element("button", "", dialog).addEventListener("click", () => dialog.close());
  dialog.addEventListener("click", (event) => {
    if (event.target !== dialog) return;
    const rect = dialog.getBoundingClientRect();
    if (
      event.clientX < rect.left ||
      event.clientX > rect.right ||
      event.clientY < rect.top ||
      event.clientY > rect.bottom
    )
      dialog.close();
  });
  input.addEventListener("input", update);
  dialog.addEventListener("keydown", (event) => {
    const links = Array.from(results.querySelectorAll("a"));
    if (event.key === "Enter" && event.target === input) links[0]?.click();
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
    event.preventDefault();
    const index = links.findIndex((link) => link === event.target);
    const next = event.key === "ArrowDown" ? index + 1 : index - 1;
    (links[next] ?? input).focus();
  });
}
