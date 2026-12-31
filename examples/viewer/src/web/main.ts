import { type Account, type Machine, OpenDeskError } from "@opendesk/client/account";
import { desk } from "./desk.ts";
import { element, show, showProblem } from "./elements.ts";
import { closeScreen, openScreen, releaseKeyboardOnShortcut } from "./screen.ts";

const form = element("sign-in", HTMLFormElement);
const email = element("email", HTMLInputElement);
const password = element("password", HTMLInputElement);
const list = element("list", HTMLUListElement);
const viewOnly = element("view-only", HTMLInputElement);

let account: Account | null = null;
let fragment = location.pathname === "/add" ? location.hash : "";
if (fragment) history.replaceState(null, "", "/add");

function machineRow(owner: Account, machine: Machine): HTMLLIElement {
  const row = document.createElement("li");
  const open = document.createElement("button");
  open.type = "button";
  open.textContent = machine.online ? "Open" : "Offline";
  open.disabled = !machine.online;
  open.addEventListener("click", () => run(() => openScreen(owner, machine, viewOnly.checked)));
  row.append(machine.name, open);
  return row;
}

async function showComputers(owner: Account | null): Promise<void> {
  account = owner;
  if (!owner) {
    show("sign-in");
    return;
  }
  if (fragment) {
    const pending = await owner.previewComputer(fragment);
    if (owner !== account) return;
    const title = element("add-title", HTMLElement);
    title.textContent = "Add " + pending.machine.name + " to " + owner.user.email + "?";
    const approve = element("approve", HTMLButtonElement);
    const cancel = element("cancel", HTMLButtonElement);
    const choices = new AbortController();
    const finish = async (confirmed: boolean) => {
      if (owner !== account || !fragment) return;
      approve.disabled = cancel.disabled = true;
      try {
        if (confirmed) await pending.approve();
        choices.abort();
        fragment = "";
        history.replaceState(null, "", "/");
        await showComputers(owner);
      } finally {
        approve.disabled = cancel.disabled = false;
      }
    };
    approve.addEventListener("click", () => run(() => finish(true)), { signal: choices.signal });
    cancel.addEventListener("click", () => run(() => finish(false)), { signal: choices.signal });
    show("add");
    return;
  }
  const machines = await owner.listMachines({ signal: AbortSignal.timeout(10_000) });
  list.replaceChildren(...machines.map((machine) => machineRow(owner, machine)));
  show("computers");
}

async function signIn(): Promise<void> {
  const signedIn = await desk.signIn({ email: email.value, password: password.value });
  form.reset();
  await showComputers(signedIn);
}

async function signOut(): Promise<void> {
  await account?.signOut();
  await showComputers(null);
}

async function attempt(work: () => void | Promise<void>): Promise<void> {
  showProblem(null);
  try {
    await work();
  } catch (error) {
    if (error instanceof OpenDeskError && error.code === "unauthorized") await showComputers(null);
    showProblem(error instanceof Error ? error.message : "Something went wrong");
  }
}

function run(work: () => void | Promise<void>): void {
  void attempt(work);
}

form.addEventListener("submit", (event) => {
  event.preventDefault();
  run(signIn);
});
element("refresh", HTMLElement).addEventListener("click", () => run(() => showComputers(account)));
element("sign-out", HTMLElement).addEventListener("click", () => run(signOut));
element("close", HTMLElement).addEventListener("click", () => {
  closeScreen();
  run(() => showComputers(account));
});
releaseKeyboardOnShortcut();
run(async () => showComputers(await desk.getAccount()));
