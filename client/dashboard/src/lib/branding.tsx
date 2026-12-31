import type { Branding } from "@opendesk/protocol";
import { createContext, type ReactNode, useContext, useLayoutEffect } from "react";
import { accentVariables } from "./accent.ts";

const STANDARD: Branding = {
  accent: null,
  logo: null,
  helpUrl: null,
  downloads: { mac: null, windows: null },
};

const BrandName = createContext("OpenDesk");
export const useBrandName = () => useContext(BrandName);
const BrandingContext = createContext(STANDARD);

export const useBranding = () => useContext(BrandingContext);

export function servedName(): string {
  const meta = document.querySelector<HTMLMetaElement>('meta[name="application-name"]');
  return meta?.content || "OpenDesk";
}

type BrandingProviderProps = { name: string; branding: Branding | undefined; children: ReactNode };

export function BrandingProvider({ name, branding = STANDARD, children }: BrandingProviderProps) {
  const { accent } = branding;

  useLayoutEffect(() => {
    if (!accent) return;
    const { style } = document.documentElement;
    const variables = Object.entries(accentVariables(accent));
    for (const [property, value] of variables) style.setProperty(property, value);
    return () => {
      for (const [property] of variables) style.removeProperty(property);
    };
  }, [accent]);

  return (
    <BrandName value={name}>
      <BrandingContext value={branding}>{children}</BrandingContext>
    </BrandName>
  );
}
