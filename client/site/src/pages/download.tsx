import { buttonClass } from "@opendesk/ui";
import { ArrowUpRight, ChevronDown, Download, Tag } from "lucide-react";
import type { SiteConfig } from "../../site.config.ts";
import computer from "../art/download.png";
import { PlatformIcon } from "../components/platform-icon.tsx";
import { SiteHeader } from "../components/site-header.tsx";
import { SiteFooter } from "../components/site-footer.tsx";

const version = "0.1.2";
const builds = [
  {
    id: "windows",
    name: "Windows",
    requirements: "10 or 11, x64 and ARM64",
    info: "Windows SmartScreen may block this unsigned installer.",
    files: [{ label: "Windows installer", file: `OpenDesk-${version}-windows-setup.exe` }],
  },
  {
    id: "mac",
    name: "Mac",
    requirements: "macOS 13 or later",
    info: "Copy to Applications. macOS may block apps without a Developer ID or notarization.",
    files: [
      { label: "Apple silicon", file: `OpenDesk-${version}-arm64-unsigned.dmg` },
      { label: "Intel", file: `OpenDesk-${version}-amd64-unsigned.dmg` },
    ],
  },
  {
    id: "linux",
    name: "Linux",
    requirements: "X11, command line",
    info: (
      <>
        Requires FFmpeg and xdotool. <a href="/docs/linux">Linux setup guide</a>
      </>
    ),
    files: [
      { label: "x64", file: `opendesk-host-${version}-linux-amd64.tar.gz` },
      { label: "ARM64", file: `opendesk-host-${version}-linux-arm64.tar.gz` },
    ],
  },
  {
    id: "server",
    name: "Self-hosted server",
    requirements: "Bun 1.4.4",
    info: (
      <>
        Includes the dashboard and setup tools. <a href="/docs/self-hosting">Self-hosting guide</a>
      </>
    ),
    files: [{ label: "Server ZIP", file: `opendesk-server-${version}.zip` }],
  },
] as const;

export function DownloadPage({ site }: { site: SiteConfig }) {
  const releases = site.githubUrl + "/releases";
  const base = `${releases}/download/v${version}/`;
  const server = new URL(site.dashboardUrl).origin;
  return (
    <>
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <SiteHeader site={site} current="download" />
      <main className="downloads shell" id="main">
        <header className="download-intro">
          <img src={computer} width={528} height={240} alt="" />
          <h1>Download OpenDesk</h1>
          <p>Install OpenDesk on the computer you want to control. Connect from any browser.</p>
          <div className="release-links">
            <span>
              <Tag size={15} aria-hidden="true" />
              Preview {version}
            </span>
            <a href={`${releases}/tag/v${version}`}>
              Release notes <ArrowUpRight size={14} aria-hidden="true" />
            </a>
            <a href={base + "SHA256SUMS"}>SHA-256 checksums</a>
          </div>
        </header>
        <div className="builds">
          {builds.map(({ id, name, requirements, info, files }) => (
            <section key={id} id={id} aria-labelledby={`${id}-title`}>
              <PlatformIcon platform={id} />
              <div className="build-info">
                <div>
                  <h2 id={`${id}-title`}>{name}</h2>
                  <span>{requirements}</span>
                </div>
                <p>{info}</p>
              </div>
              <div className="build-links">
                {files.map(({ label, file }) => (
                  <a
                    key={file}
                    className={buttonClass({ variant: "secondary", size: "md" })}
                    href={base + file}
                    aria-label={
                      files.length === 1 ? `Download ${label}` : `Download ${name} for ${label}`
                    }
                  >
                    <Download size={16} aria-hidden="true" />
                    {label}
                  </a>
                ))}
              </div>
            </section>
          ))}
        </div>
        <div className="download-help">
          <h2 className="ui-visually-hidden">Setup and updates</h2>
          <details>
            <summary>
              How do I connect after installing?
              <ChevronDown size={18} aria-hidden="true" />
            </summary>
            <p>
              Open the app and check the server address. Use <strong>{server}</strong> to sign in or{" "}
              <a href={site.dashboardUrl}>create an account</a> here. If you use a different server,
              enter its HTTPS address before signing in.
            </p>
            <p>
              Approve the computer, then open the same dashboard in your browser and select{" "}
              <strong>Connect</strong>. See the <a href="/docs/setup#the-host-app">setup guide</a>{" "}
              for details.
            </p>
          </details>
          <details>
            <summary>
              Which Mac download do I need?
              <ChevronDown size={18} aria-hidden="true" />
            </summary>
            <p>
              Choose <strong>About This Mac</strong> from the Apple menu. If you see an Apple
              M-series chip, choose Apple silicon. If you see an Intel processor, choose Intel.
            </p>
          </details>
          <details>
            <summary>
              How do updates work?
              <ChevronDown size={18} aria-hidden="true" />
            </summary>
            <p>
              Turn on automatic checks in Settings. Windows installs updates when idle. On Mac,
              confirm the update while at your computer in case you need to sign in or grant
              permissions again. Both apps check opendesk.rip and verify the OpenDesk signature and
              the downloaded file.
            </p>
            <p>On Linux, download the latest archive and replace the host binary manually.</p>
          </details>
        </div>
      </main>
      <SiteFooter site={site} />
    </>
  );
}
