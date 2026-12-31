import type { ComponentProps } from "react";
import { useBranding } from "../lib/branding.tsx";

export function HelpLink({ children = "Help", ...props }: Omit<ComponentProps<"a">, "href">) {
  const { helpUrl } = useBranding();
  if (!helpUrl) return null;
  return (
    <a {...props} href={helpUrl} target="_blank" rel="noopener noreferrer">
      {children}
    </a>
  );
}
