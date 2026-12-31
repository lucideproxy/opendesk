import { buttonClass } from "@opendesk/ui";
import type { SiteConfig } from "../../site.config.ts";
import deskMedium from "../art/desk-medium.png";
import deskNarrow from "../art/desk-narrow.png";
import deskWide from "../art/desk-wide.png";
import dashboardMedium from "../pictures/dashboard-medium.webp";
import dashboardPhone from "../pictures/dashboard-phone.webp";
import dashboardWide from "../pictures/dashboard-wide.webp";
import { HEADLINE } from "../headline.ts";

export function Hero({ site }: { site: SiteConfig }) {
  return (
    <section className="hero" aria-labelledby="hero-title">
      <div className="hero-words shell">
        <h1 id="hero-title">
          {HEADLINE[0]} <span>{HEADLINE[1]}</span>
        </h1>
        <p>Free, open-source remote desktop for Windows, macOS and Linux</p>
        <div className="hero-actions">
          <a href="#self-host" className={buttonClass({ variant: "primary", size: "lg" })}>
            Host it yourself
          </a>
          <a href={site.githubUrl} className={buttonClass({ variant: "secondary", size: "lg" })}>
            View on GitHub
          </a>
        </div>
      </div>
      <div className="hero-stage">
        <picture className="hero-desk">
          <source media="(min-width: 1008px)" srcSet={deskWide} width={2160} height={795} />
          <source media="(min-width: 768px)" srcSet={deskMedium} width={1200} height={795} />
          <img src={deskNarrow} width={780} height={699} alt="" />
        </picture>
        <picture className="hero-screen">
          <source media="(min-width: 1008px)" srcSet={dashboardWide} width={1920} height={1008} />
          <source media="(min-width: 768px)" srcSet={dashboardMedium} width={1440} height={1008} />
          <img
            src={dashboardPhone}
            width={800}
            height={1440}
            alt="The OpenDesk dashboard shows online computers with pixel art matching each laptop or desktop"
          />
        </picture>
      </div>
    </section>
  );
}
