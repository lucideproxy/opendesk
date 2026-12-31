import { Download } from "lucide-react";
import { buttonVariants } from "@/components/ui/button";
import { useBranding, useBrandName } from "../lib/branding.tsx";

export function installerUrl(value: unknown): string | null {
  if (typeof value !== "string" || !value.trim()) return null;
  try {
    const url = new URL(value, window.location.origin);
    if (url.username || url.password || url.protocol !== "https:") return null;
    if (
      !value.startsWith("https://") &&
      (!value.startsWith("/") || url.origin !== window.location.origin)
    )
      return null;
    return url.href;
  } catch {
    return null;
  }
}

export function HostDownloads() {
  const name = useBrandName();
  const { downloads: hosted } = useBranding();
  const downloads = [
    {
      platform: "Mac",
      url: hosted.mac ?? installerUrl(import.meta.env.VITE_OPENDESK_MAC_DOWNLOAD),
    },
    {
      platform: "Windows",
      url: hosted.windows ?? installerUrl(import.meta.env.VITE_OPENDESK_WINDOWS_DOWNLOAD),
    },
  ].flatMap(({ platform, url }) => (url ? [{ platform, url }] : []));
  if (!downloads.length) return null;
  return (
    <div className="flex flex-wrap gap-2">
      {downloads.map(({ platform, url }) => (
        <a
          key={platform}
          href={url}
          rel="noreferrer"
          className={buttonVariants({ variant: "outline", className: "flex-1" })}
          aria-label={`Download ${name} for ${platform}`}
        >
          <Download aria-hidden="true" />
          {platform}
        </a>
      ))}
    </div>
  );
}
