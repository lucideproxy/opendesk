import { Logo } from "@opendesk/ui";
import { cn } from "cn";
import { useBranding } from "../lib/branding.tsx";

export function BrandMark({ className }: { className: string }) {
  const { logo } = useBranding();
  if (!logo) return <Logo className={cn("w-auto text-brand", className)} />;
  return <img src={logo} alt="" className={cn("w-auto max-w-40 object-contain", className)} />;
}
