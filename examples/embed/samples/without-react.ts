import { connect, type GetGrant, type Session } from "@dididesk/client";

export type DesktopOptions = {
  serverUrl: string;
  machineId: string;
  hostKey: string;
  getGrant: GetGrant;
};

function releaseKeyboardOnShortcut(input: HTMLElement): void {
  input.addEventListener(
    "keydown",
    (event) => {
      if (!(event.ctrlKey && event.altKey && event.shiftKey && event.code === "KeyM")) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      input.blur();
    },
    { capture: true },
  );
}

export function didiDesktop(container: HTMLElement, options: DesktopOptions): Session {
  const video = document.createElement("video");
  const input = document.createElement("div");
  Object.assign(video.style, { width: "100%", height: "100%", objectFit: "contain" });
  Object.assign(input.style, { position: "absolute", inset: "0" });
  input.setAttribute("role", "application");
  input.setAttribute("aria-label", "Remote screen. Ctrl+Alt+Shift+M releases the keyboard.");
  container.style.position = "relative";
  container.replaceChildren(video, input);
  releaseKeyboardOnShortcut(input);

  const session = connect({ ...options, video, input });
  session.on("state", (state) => {
    container.dataset["status"] = state.status;
  });
  session.on("error", (error) => console.warn(error.code, error.message));
  return session;
}
