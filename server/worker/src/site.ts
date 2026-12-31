const SITE_PATHS = new Set([
  "/",
  "/favicon.svg",
  "/og.png",
  "/download",
  "/download/",
  "/updates.json",
  "/robots.txt",
  "/sitemap.xml",
  "/docs",
  "/docs/",
  "/docs/search.json",
  "/llms.txt",
  "/llms-full.txt",
]);
const DOC_PAGE = /^\/docs\/[a-z0-9]+(?:-[a-z0-9]+)*(?:\/|\.md)?$/;

export function belongsToSite(pathname: string): boolean {
  return SITE_PATHS.has(pathname) || pathname.startsWith("/site/") || DOC_PAGE.test(pathname);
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
