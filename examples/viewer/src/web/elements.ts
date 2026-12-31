export function element<T extends HTMLElement>(id: string, type: new () => T): T {
  const found = document.getElementById(id);
  if (!(found instanceof type)) throw new Error(`the page has no #${id}`);
  return found;
}

const VIEWS = ["sign-in", "add", "computers", "viewer"] as const;

export function show(view: (typeof VIEWS)[number]): void {
  for (const id of VIEWS) element(id, HTMLElement).hidden = id !== view;
}

export function showProblem(message: string | null): void {
  const problem = element("problem", HTMLElement);
  problem.hidden = message === null;
  problem.textContent = message;
}
