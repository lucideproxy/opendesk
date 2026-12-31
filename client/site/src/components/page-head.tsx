import type { SiteConfig } from "../../site.config.ts";
import type { PageName } from "../render.tsx";
import { HEADLINE } from "../headline.ts";

const TITLE = "OpenDesk: " + HEADLINE.join(" ").toLowerCase();
const DESCRIPTION =
  "Control a Windows, Mac or Linux computer from your browser. OpenDesk is a free, open-source remote desktop you can self-host or embed in your product.";

type Props = { page: PageName; site: SiteConfig };

export function SocialImage({ site }: { site: SiteConfig }) {
  const image = `${site.origin}/og.png?v=desktop`;
  const alt = `A lit doorway in a dark field beneath the words “${HEADLINE.join(" ")}”`;
  return (
    <>
      <meta property="og:image" content={image} />
      <meta property="og:image:width" content="1200" />
      <meta property="og:image:height" content="630" />
      <meta property="og:image:alt" content={alt} />
      <meta name="twitter:card" content="summary_large_image" />
      <meta name="twitter:image" content={image} />
      <meta name="twitter:image:alt" content={alt} />
    </>
  );
}

export function PageHead({ page, site }: Props) {
  if (page === "not-found") {
    return (
      <>
        <title>{`Page not found: ${site.name}`}</title>
        <meta name="robots" content="noindex" />
      </>
    );
  }
  const download = page === "download";
  const url = `${site.origin}/${download ? "download" : ""}`;
  const title = download ? "Download OpenDesk for Windows, Mac and Linux" : TITLE;
  const description = download
    ? "Get the OpenDesk desktop preview. Install the host on the computer you want to control and sign in through your own server or opendesk.rip."
    : DESCRIPTION;
  return (
    <>
      <title>{title}</title>
      <meta name="description" content={description} />
      <link rel="canonical" href={url} />
      <meta property="og:type" content="website" />
      <meta property="og:site_name" content={site.name} />
      <meta property="og:title" content={title} />
      <meta property="og:description" content={description} />
      <meta property="og:url" content={url} />
      <SocialImage site={site} />
    </>
  );
}
