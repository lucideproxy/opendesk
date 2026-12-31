import { type BrandAssets, brandAssetUrl } from "@opendesk/server";

export type Brand = { name: string; assets: BrandAssets };

export function brandPage(html: string, { name, assets }: Brand): string {
  const favicon = brandAssetUrl("favicon", assets);
  const page = new HTMLRewriter()
    .on("title", {
      element: (title) => {
        title.setInnerContent(name);
      },
    })
    .on('meta[name="application-name"]', {
      element: (meta) => {
        meta.setAttribute("content", name);
      },
    });
  if (favicon && assets.favicon) {
    const { type } = assets.favicon;
    page
      .on('link[rel="icon"]', {
        element: (link) => {
          link.setAttribute("href", favicon);
          link.setAttribute("type", type);
        },
      })
      .on('link[rel="apple-touch-icon"]', {
        element: (link) => {
          if (type === "image/png") link.setAttribute("href", favicon);
          else link.remove();
        },
      });
  }
  return page.transform(html);
}
