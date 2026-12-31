import { Wordmark } from "@opendesk/ui";
import {
  ArrowLeft,
  ArrowRight,
  ArrowUpRight,
  BookOpen,
  ChevronRight,
  Copy,
  FileText,
  Menu,
  Search,
  X,
} from "lucide-react";
import { renderToStaticMarkup } from "react-dom/server";
import type { DocumentPage, Guide } from "../../prerender/guides.ts";
import type { SiteConfig } from "../../site.config.ts";
import { Manual } from "../docs/manual.tsx";
import { SocialImage } from "../components/page-head.tsx";
import type { RenderedPage } from "../render.tsx";

function Contents({ pages, current }: { pages: Guide[]; current: Guide }) {
  return (
    <nav aria-label="Guides" className="contents">
      {[...new Set(pages.map((p) => p.section))].map((section) => (
        <section key={section}>
          <h2>{section}</h2>
          {pages
            .filter((p) => p.section === section)
            .map((p) => (
              <a
                key={p.slug}
                href={p.url}
                aria-current={p.slug === current.slug ? "page" : undefined}
              >
                {p.label}
              </a>
            ))}
        </section>
      ))}
    </nav>
  );
}

function GuideHeader({ site }: { site: SiteConfig }) {
  return (
    <header className="docs-header">
      <div className="docs-shell">
        <div className="identity">
          <a href="/" aria-label="OpenDesk home">
            <Wordmark size="md" />
          </a>
          <span>/</span>
          <a href="/docs/">Docs</a>
        </div>
        <button
          type="button"
          className="open-search"
          hidden
          aria-label="Search documentation"
          aria-haspopup="dialog"
        >
          <Search size={16} />
          <span>Search docs</span>
          <kbd>⌘ K</kbd>
        </button>
        <nav className="external" aria-label="Main">
          <a href={site.githubUrl}>
            GitHub <ArrowUpRight size={14} />
          </a>
          <a href={site.dashboardUrl}>
            Dashboard <ArrowUpRight size={14} />
          </a>
        </nav>
      </div>
    </header>
  );
}

function Outline({ page }: { page: DocumentPage }) {
  const sections = page.headings.filter((h) => h.depth === 2);
  return (
    <aside className="outline">
      {sections.length > 0 && (
        <nav aria-label="On this page">
          <h2>On this page</h2>
          {sections.map((h) => (
            <a href={"#" + h.id} key={h.id}>
              {h.label}
            </a>
          ))}
        </nav>
      )}
      <div className="resources">
        <h2>For agents</h2>
        <a href="/docs/agents.md">
          Agent guide <ArrowUpRight size={14} />
        </a>
        <a href="/llms.txt">
          llms.txt <ArrowUpRight size={14} />
        </a>
        <a href="/llms-full.txt">
          llms-full.txt <ArrowUpRight size={14} />
        </a>
      </div>
    </aside>
  );
}

function GuideSearch() {
  return (
    <dialog aria-label="Search documentation" id="doc-search">
      <div className="query">
        <Search size={19} />
        <input
          autoComplete="off"
          type="search"
          placeholder="Search documentation"
          aria-label="Search documentation"
          aria-controls="matches"
        />
        <button type="button" aria-label="Close search">
          <X size={18} />
        </button>
      </div>
      <p role="status"></p>
      <div id="matches"></div>
    </dialog>
  );
}

function Article({ page, pages, site }: { page: DocumentPage; pages: Guide[]; site: SiteConfig }) {
  const index = pages.indexOf(page);
  const previous = pages[index - 1];
  const next = pages[index + 1];
  const overview = page.slug === "index";
  return (
    <main id="article" className={overview ? "overview" : undefined}>
      <div className="actions">
        <div className="crumb">
          <BookOpen size={15} />
          {page.section}
          <ChevronRight size={14} />
          {page.label}
        </div>
        <a href={page.raw} aria-label="View Markdown">
          <FileText size={15} />
          <span>Markdown</span>
        </a>
        <button type="button" id="copy-page" hidden>
          <Copy size={14} />
          <span aria-live="polite">Copy for AI</span>
        </button>
      </div>
      <article>
        {overview && <Manual />}
        <h1>{page.title}</h1>
        <div className="prose" dangerouslySetInnerHTML={{ __html: page.html }} />
      </article>
      <a className="edit" href={site.githubUrl + "/edit/main/" + page.file}>
        Edit on GitHub <ArrowUpRight size={14} />
      </a>
      <nav className="adjacent" aria-label="Other guides">
        {previous && (
          <a href={previous.url}>
            <ArrowLeft size={16} />
            <span>
              <small>Previous</small>
              {previous.label}
            </span>
          </a>
        )}
        {next && (
          <a href={next.url} rel="next">
            <span>
              <small>Next</small>
              {next.label}
            </span>
            <ArrowRight size={16} />
          </a>
        )}
      </nav>
      <template id="source">{page.markdown}</template>
      <template id="copy-control">
        <button type="button" aria-label="Copy code">
          <Copy size={14} />
          <span aria-live="polite">Copy</span>
        </button>
      </template>
    </main>
  );
}

export function renderGuide(
  page: DocumentPage,
  pages: DocumentPage[],
  site: SiteConfig,
): RenderedPage {
  const title = page.slug === "index" ? page.title : page.title + " · OpenDesk docs";
  return {
    head: renderToStaticMarkup(
      <>
        <title>{title}</title>
        <meta name="description" content={page.description} />
        <meta property="og:title" content={title} />
        <meta property="og:description" content={page.description} />
        <SocialImage site={site} />
        <link rel="canonical" href={site.origin + page.url} />
        <link rel="alternate" type="text/markdown" href={site.origin + page.raw} />
      </>,
    ),
    body: renderToStaticMarkup(
      <>
        <a className="skip-link" href="#article">
          Skip to article
        </a>
        <GuideHeader site={site} />
        <div className="docs-shell layout">
          <aside className="sidebar">
            <Contents pages={pages} current={page} />
          </aside>
          <details className="mobile-nav">
            <summary>
              <Menu size={17} /> Browse guides
            </summary>
            <Contents pages={pages} current={page} />
          </details>
          <Article page={page} pages={pages} site={site} />
          <Outline page={page} />
        </div>
        <GuideSearch />
      </>,
    ),
  };
}
