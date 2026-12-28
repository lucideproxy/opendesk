const SITE_FILES = new Set(["/", "/favicon.svg", "/og.png", "/robots.txt", "/sitemap.xml"]);

export function belongsToSite(pathname: string): boolean {
  return SITE_FILES.has(pathname) || pathname.startsWith("/site/");
}

export function redirectToPublicOrigin(url: URL, publicOrigin: string): Response | null {
  const insecure = url.protocol === "http:" && publicOrigin === `https://${url.host}`;
  const moved =
    url.hostname.endsWith(".workers.dev") &&
    url.origin !== publicOrigin &&
    !url.pathname.startsWith("/api/");
  if (!insecure && !moved) return null;
  return Response.redirect(`${publicOrigin}${url.pathname}${url.search}`, 308);
}
