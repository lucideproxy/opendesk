import type { HtmlTagDescriptor, Plugin } from "vite";

const ABOVE_THE_FOLD = /geist-(pixel|sans)[^/]*\.woff2$/;

export function preloadFonts(): Plugin {
  return {
    name: "dididesk-preload-fonts",
    transformIndexHtml: {
      order: "post",
      handler(_html, { bundle }): HtmlTagDescriptor[] {
        return Object.keys(bundle ?? {})
          .filter((file) => ABOVE_THE_FOLD.test(file))
          .map((file) => ({
            tag: "link",
            attrs: {
              rel: "preload",
              as: "font",
              type: "font/woff2",
              href: `/${file}`,
              crossorigin: "",
            },
            injectTo: "head-prepend",
          }));
      },
    },
  };
}
