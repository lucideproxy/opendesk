import type { SiteConfig } from "../../site.config.ts";
import type { PageName } from "../render.tsx";

const TITLE = "OpenDesk: your desktop, in a browser tab";
const DESCRIPTION =
  "Control a Windows, Mac or Linux computer from your browser. OpenDesk is a free, open-source remote desktop you can self-host or embed in your product.";

type Props = { page: PageName; site: SiteConfig };

export function PageHead({ page, site }: Props) {
  if (page === "not-found") {
    return (
      <>
        <title>{`Page not found: ${site.name}`}</title>
        <meta name="robots" content="noindex" />
      </>
    );
  }
  const url = `${site.origin}/`;
  return (
    <>
      <title>{TITLE}</title>
      <meta name="description" content={DESCRIPTION} />
      <link rel="canonical" href={url} />
      <meta property="og:type" content="website" />
      <meta property="og:site_name" content={site.name} />
      <meta property="og:title" content={TITLE} />
      <meta property="og:description" content={DESCRIPTION} />
      <meta property="og:url" content={url} />
      <meta property="og:image" content={`${site.origin}/og.png`} />
      <meta property="og:image:width" content="1200" />
      <meta property="og:image:height" content="630" />
      <meta
        property="og:image:alt"
        content="A lit doorway standing in a dark field, under the words Your Mac, in a browser tab"
      />
      <meta name="twitter:card" content="summary_large_image" />
    </>
  );
}
