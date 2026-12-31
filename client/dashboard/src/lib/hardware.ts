import type { Machine } from "@opendesk/protocol";
import type { DitherScene } from "@opendesk/ui";
import { PLATFORM_NAMES } from "./format.ts";

type Hardware = { scene: DitherScene; label: string };

export function hardware({ formFactor, platform }: Machine): Hardware {
  const mac = platform === "macos";
  const system = PLATFORM_NAMES[platform];
  switch (formFactor) {
    case undefined:
      break;
    case "laptop":
      return { scene: formFactor, label: mac ? "MacBook" : `${system} laptop` };
    case "desktop":
      return { scene: formFactor, label: mac ? "Mac desktop" : `${system} desktop` };
    case "all-in-one":
      return { scene: formFactor, label: mac ? "iMac" : `${system} all-in-one` };
    case "mini":
      return { scene: formFactor, label: mac ? "Mac mini" : `${system} mini PC` };
    case "studio":
      if (mac) return { scene: formFactor, label: "Mac Studio" };
  }
  return { scene: "desk", label: mac ? "Mac" : `${system} computer` };
}
