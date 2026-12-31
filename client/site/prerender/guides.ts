import { existsSync, readFileSync, statSync } from "node:fs";
import { dirname, relative, resolve, sep } from "node:path";
import { Marked, Renderer, type Tokens } from "marked";
import type { SiteConfig } from "../site.config.ts";

const root = resolve(import.meta.dirname, "../../..");
const catalog = [
  [
    "Start here",
    [
      ["index", "Overview", "Choose a guide or give your coding agent the docs."],
      ["setup", "First connection", "Install a host and connect from your browser or phone."],
      ["agents", "Coding agents", "Prompts, integration paths and checks for AI coding tools."],
    ],
  ],
  [
    "Build with OpenDesk",
    [
      [
        "integration-quickstart",
        "Integration quickstart",
        "Add a launch link or build an authorized viewer.",
      ],
      ["embedding", "React & embedding", "Use your own login and sign short-lived viewer grants."],
      ["sdk", "TypeScript SDK", "Account, browser, session and input APIs."],
      ["hosted-integrations", "Multiple sites", "Share one dashboard across launch domains."],
      ["custom-server", "Custom backend", "Run OpenDesk inside a Bun server."],
    ],
  ],
  [
    "Run a server",
    [
      ["self-hosting", "Self-hosting", "Configure Docker, TLS, branding and TURN."],
      ["security-events", "Security events", "Configure operational logs and data retention."],
      ["linux", "Linux host", "Set up capture and control on X11."],
    ],
  ],
  [
    "Remote sessions",
    [
      ["streaming", "Stream quality", "Tune resolution, latency, bitrate and frame rate."],
      ["audio", "Sound", "Enable system audio and manage permissions."],
      ["gamepad", "Game controllers", "Connect a controller and test remote input."],
    ],
  ],
  [
    "Reference",
    [
      ["architecture", "Architecture", "Understand the trust model and system components."],
      ["protocol", "Protocol", "HTTP, signaling, grant fields and data channels."],
      ["host", "Host contract", "Implement a native host platform."],
      ["releasing", "Releases", "Build and verify release artifacts."],
    ],
  ],
] as const;

export const guides = catalog.flatMap(([section, items]) =>
  items.map(([slug, label, description]) => ({
    section,
    slug,
    label,
    description,
    file: slug === "sdk" ? "client/sdk/README.md" : `docs/${slug}.md`,
    url: slug === "index" ? "/docs/" : `/docs/${slug}`,
    raw: `/docs/${slug}.md`,
  })),
);

export type Guide = (typeof guides)[number];
export type Heading = { id: string; label: string; depth: number };
export type DocumentPage = Guide & {
  title: string;
  headings: Heading[];
  html: string;
  markdown: string;
  search: SearchEntry[];
};
export type SearchEntry = { title: string; url: string; section: string; text: string };

const textOf = (text: string) =>
  text
    .replace(/<[^>]*>/g, "")
    .replaceAll("&amp;", "&")
    .replaceAll("&#39;", "'")
    .replaceAll("&quot;", '"')
    .replaceAll("&lt;", "<")
    .replaceAll("&gt;", ">")
    .trim();
function resolveLink(href: string, from: Guide, site: SiteConfig, raw: boolean): string {
  if (href.startsWith("#")) return raw ? site.origin + from.raw + href : href;
  if (href.startsWith("/") && !href.startsWith("//")) return raw ? site.origin + href : href;
  if (/^(https?:|mailto:)/i.test(href)) return href;
  if (/^[a-z][\w+.-]*:|^\/\//i.test(href)) throw new Error("Unsupported guide link " + href);
  const [file = "", hash] = href.split("#");
  const path = relative(root, resolve(root, dirname(from.file), file))
    .split(sep)
    .join("/");
  const anchor = hash ? "#" + hash : "";
  if (path.startsWith("..") || !existsSync(resolve(root, path)))
    throw new Error(`Broken link in ${from.file}: ${href}`);
  const target = guides.find((guide) => guide.file === path);
  if (target) return (raw ? site.origin + target.raw : target.url) + anchor;
  const kind = statSync(resolve(root, path)).isDirectory() ? "tree" : "blob";
  return `${site.githubUrl}/${kind}/main/${path}${anchor}`;
}

function rewriteLinks(source: string, guide: Guide, site: SiteConfig, raw: boolean) {
  return source
    .split(/(^```[^\n]*\n[\s\S]*?^```[ \t]*$)/gm)
    .map((part, index) =>
      index % 2
        ? part
        : part.replace(
            /\]\(([^\s)]+)\)/g,
            (_match, href: string) => "](" + resolveLink(href, guide, site, raw) + ")",
          ),
    )
    .join("");
}

export function compileGuide(guide: Guide, site: SiteConfig): DocumentPage {
  let source = readFileSync(resolve(root, guide.file), "utf8");
  if (guide.slug === "agents" || guide.slug === "index") {
    source = source.replaceAll(
      "Read docs/agents.md in the OpenDesk repository",
      "Read " + site.origin + "/docs/agents.md",
    );
  }
  if (guide.slug === "index") {
    source = source.replace(/`(\/llms(?:-full)?\.txt)`/g, "[`$1`]($1)");
  }
  const title = source.match(/^# (.+)$/m)?.[1];
  if (!title) throw new Error("Missing title in " + guide.file);
  const markdown = rewriteLinks(source, guide, site, true);
  const headings: Heading[] = [];
  const slugs = new Set<string>();
  const search: SearchEntry[] = [
    { title, section: guide.section, url: guide.url, text: guide.description },
  ];
  const parser = new Marked({
    async: false,
    gfm: true,
    renderer: {
      html({ text }) {
        return text.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
      },
      heading(this: Renderer, { tokens, depth }: Tokens.Heading) {
        if (depth === 1) return "";
        const inline = this.parser.parseInline(tokens);
        const label = textOf(inline);
        const base =
          label
            .toLowerCase()
            .replace(/[^\p{L}\p{N}\s_-]/gu, "")
            .trim()
            .replace(/\s+/g, "-") || "section";
        let id = base;
        for (let i = 1; slugs.has(id); i++) id = base + "-" + String(i);
        slugs.add(id);
        headings.push({ id, label, depth });
        search.push({ title: label, section: guide.label, url: guide.url + "#" + id, text: "" });
        return `<h${depth} id="${id}"><a href="#${id}">${inline}</a></h${depth}>`;
      },
      table(this: Renderer, token: Tokens.Table) {
        return (
          '<div class="table-wrap" role="region" tabindex="0" aria-label="Scrollable table">' +
          String(Renderer.prototype.table.call(this, token)) +
          "</div>"
        );
      },
    },
  });
  const html = parser.parse(rewriteLinks(source, guide, site, false), { async: false });
  const sections = html.split(/<h[2-6] id="[^"]+">/);
  for (const [i, entry] of search.entries()) {
    const body = textOf((sections[i] ?? "").replace(/<[^>]+>/g, " "));
    entry.text = (entry.text + " " + body).replace(/\s+/g, " ").trim();
  }
  return { ...guide, title, headings, markdown, html, search };
}

export function documentation(site: SiteConfig) {
  const pages = guides.map((guide) => compileGuide(guide, site));
  const index = [
    "# OpenDesk",
    "> Open-source remote desktop. Read the agent guide first for integration tasks.",
  ];
  for (const [section] of catalog) {
    index.push(
      "## " + section,
      pages
        .filter((page) => page.section === section)
        .map((page) => `- [${page.label}](${site.origin}${page.raw}): ${page.description}`)
        .join("\n"),
    );
  }
  index.push(
    "## Optional",
    `- [Full text](${site.origin}/llms-full.txt): All guides in one Markdown file.`,
  );
  const files = new Map<string, string>(pages.map((page) => [page.raw, page.markdown]));
  files.set("/llms.txt", index.join("\n\n") + "\n");
  files.set("/llms-full.txt", pages.map((page) => page.markdown.trim()).join("\n\n---\n\n") + "\n");
  files.set("/docs/search.json", JSON.stringify(pages.flatMap((page) => page.search)));
  return { pages, files };
}
