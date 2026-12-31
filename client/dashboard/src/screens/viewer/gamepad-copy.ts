import type { GamepadMode, GamepadReport } from "@opendesk/react";

type ModeOption = { value: GamepadMode; label: string };
type ModeGroup = { label: string; options: readonly ModeOption[] };

const VIRTUAL: ModeGroup = {
  label: "Virtual controller",
  options: [
    { value: "xbox", label: "Xbox" },
    { value: "playstation", label: "PlayStation" },
  ],
};

const MAPPED: ModeGroup = {
  label: "Mapped controls",
  options: [{ value: "keyboard", label: "Keyboard and mouse" }],
};

export function modeGroups(platform: string): readonly ModeGroup[] {
  return platform === "windows" ? [VIRTUAL, MAPPED] : [MAPPED];
}

export function describeGamepad({ mode, controller, host }: GamepadReport, machineName: string) {
  switch (host) {
    case "driver-missing":
      return `${machineName} doesn't have the ViGEmBus driver. Keyboard and mouse works without it.`;
    case "unsupported":
      return `${machineName} can't add a virtual controller. Keyboard and mouse still works.`;
    case "failed":
      return `${machineName} couldn't add the controller. Turn it off and on to try again.`;
    case "waiting":
      return `Adding a controller to ${machineName}.`;
    case "ready":
      break;
  }
  switch (controller) {
    case "blocked":
      return "This browser doesn't let this page read controllers.";
    case "missing":
      return "Press a button on your controller.";
    case "unrecognized":
      return "This browser doesn't recognize your controller.";
    case "connected":
      return mode === "keyboard"
        ? "Your controller presses keys and moves the mouse. Apps won't see a controller."
        : `${machineName} sees a controller.`;
  }
}
