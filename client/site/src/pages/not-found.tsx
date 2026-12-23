import { buttonClass } from "@dididesk/ui";
import type { SiteConfig } from "../../site.config.ts";
import closedDoor from "../art/closed-door.png";
import { SiteHeader } from "../components/site-header.tsx";

export function NotFound({ site }: { site: SiteConfig }) {
  return (
    <>
      <SiteHeader site={site} />
      <main className="not-found">
        <img src={closedDoor} width={800} height={160} alt="" />
        <div className="shell">
          <h1>Nothing at this address</h1>
          <p>The page may have moved, or the link has a typo.</p>
          <a href="/" className={buttonClass({ variant: "primary", size: "lg" })}>
            Go to the home page
          </a>
        </div>
      </main>
    </>
  );
}
