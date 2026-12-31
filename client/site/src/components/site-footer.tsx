import { Wordmark } from "@opendesk/ui";
import type { SiteConfig } from "../../site.config.ts";

export function SiteFooter({ site }: { site: SiteConfig }) {
  const links = [
    { href: site.dashboardUrl, label: "Dashboard" },
    { href: "/download", label: "Download" },
    { href: site.githubUrl, label: "GitHub" },
    { href: "/docs/", label: "Docs" },
    { href: `${site.githubUrl}/issues`, label: "Report a problem" },
    { href: `${site.githubUrl}/blob/main/LICENSE`, label: "Apache-2.0" },
  ];
  return (
    <footer className="site-footer shell">
      <Wordmark size="sm" />
      <ul>
        {links.map(({ href, label }) => (
          <li key={label}>
            <a href={href}>{label}</a>
          </li>
        ))}
      </ul>
    </footer>
  );
}
