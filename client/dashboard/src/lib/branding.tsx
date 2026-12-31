import type { Branding } from "@opendesk/protocol";
import { createContext, type ReactNode, useContext, useLayoutEffect } from "react";
import { accentVariables } from "./accent.ts";

const STANDARD: Branding = {
  accent: null,
  logo: null,
  helpUrl: null,
  downloads: { mac: null, windows: null },
};

const BrandingContext = createContext(STANDARD);

export const useBranding = () => useContext(BrandingContext);

export function servedName(): string {
  const meta = document.querySelector<HTMLMetaElement>('meta[name="application-name"]');
  return meta?.content || "OpenDesk";
}

type BrandingProviderProps = { branding: Branding | undefined; children: ReactNode };

export function BrandingProvider({ branding = STANDARD, children }: BrandingProviderProps) {
  const { accent } = branding;

  useLayoutEffect(() => {
    if (!accent) return;
    const { style } = document.documentElement;
    const variables = Object.entries(accentVariables(accent));
    for (const [name, value] of variables) style.setProperty(name, value);
    return () => {
      for (const [name] of variables) style.removeProperty(name);
    };
  }, [accent]);

  return <BrandingContext value={branding}>{children}</BrandingContext>;
}
