import { Gamepad2, type LucideIcon, Monitor, Settings } from "lucide-react";
import { HOME } from "../../lib/router.ts";

type Section = { href: string; label: string; icon: LucideIcon };

export const SECTIONS: readonly Section[] = [
  { href: HOME, label: "Machines", icon: Monitor },
  { href: "/consoles", label: "Consoles", icon: Gamepad2 },
  { href: "/settings", label: "Settings", icon: Settings },
];
