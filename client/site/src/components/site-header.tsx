import { Wordmark } from "@opendesk/ui";
import type { SiteConfig } from "../../site.config.ts";

export function SiteHeader({ site, current }: { site: SiteConfig; current?: "download" }) {
  return (
    <header className="site-header shell">
      <a href="/" className="site-home" aria-label={`${site.name} home`}>
        <Wordmark size="md" />
      </a>
      <nav aria-label="Main">
        <ul>
          <li>
            <a href="/#self-host">Self-host</a>
          </li>
          <li>
            <a href="/#embed">Embed</a>
          </li>
          <li>
            <a href="/download" aria-current={current === "download" ? "page" : undefined}>
              Download
            </a>
          </li>
          <li>
            <a href="/docs/">Docs</a>
          </li>
          <li>
            <a href={site.dashboardUrl}>Dashboard</a>
          </li>
        </ul>
      </nav>
    </header>
  );
}
