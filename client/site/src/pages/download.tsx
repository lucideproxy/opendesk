import { buttonClass } from "@opendesk/ui";
import { Download } from "lucide-react";
import type { SiteConfig } from "../../site.config.ts";
import desk from "../../../../brand/desk.png";
import { SiteHeader } from "../components/site-header.tsx";
import { SiteFooter } from "../components/site-footer.tsx";

const version = "0.1.0";
const builds = [
  {
    id: "windows",
    name: "Windows",
    requirements: "Windows 10 or 11 · x64 and ARM64",
    info: "The installer is unsigned. Windows SmartScreen may warn you or block installation.",
    files: [{ label: "Windows installer", file: `OpenDesk-${version}-windows-setup.exe` }],
  },
  {
    id: "mac",
    name: "Mac",
    requirements: "macOS 13 or later",
    info: "This build has no Apple Developer ID or notarization. macOS may block it. Copy the app to Applications before opening it.",
    files: [
      { label: "Apple silicon", file: `OpenDesk-${version}-arm64-unsigned.dmg` },
      { label: "Intel", file: `OpenDesk-${version}-amd64-unsigned.dmg` },
    ],
  },
  {
    id: "linux",
    name: "Linux",
    requirements: "X11 · Command line",
    info: (
      <>
        Install FFmpeg and xdotool, then follow the <a href="/docs/linux">Linux guide</a>. Update
        manually by replacing the host binary.
      </>
    ),
    files: [
      { label: "Linux x64", file: `opendesk-host-${version}-linux-amd64.tar.gz` },
      { label: "ARM64", file: `opendesk-host-${version}-linux-arm64.tar.gz` },
    ],
  },
];

export function DownloadPage({ site }: { site: SiteConfig }) {
  const releases = site.githubUrl + "/releases";
  const base = `${releases}/download/v${version}/`;
  return (
    <>
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <SiteHeader site={site} />
      <main className="downloads shell" id="main">
        <header>
          <img src={desk} width={280} height={96} alt="" />
          <h1>Download OpenDesk</h1>
          <p>Install the host on the computer you want to control. Connect from any browser.</p>
          <p className="release-links">
            <strong>Preview {version}</strong>{" "}
            <a href={`${releases}/tag/v${version}`}>Release notes</a>{" "}
            <a href={base + "SHA256SUMS"}>SHA-256 checksums</a>
          </p>
        </header>
        <div className="builds">
          {builds.map(({ id, name, requirements, info, files }) => (
            <section key={id} id={id}>
              <h2>{name}</h2>
              <p className="platform">{requirements}</p>
              <p>{info}</p>
              <div className="build-links">
                {files.map(({ label, file }, index) => (
                  <a
                    key={file}
                    className={buttonClass({
                      variant: index === 0 ? "primary" : "secondary",
                      size: "md",
                    })}
                    href={base + file}
                    aria-label={`Download ${name} · ${label} (${file.slice(file.lastIndexOf(".") + 1)})`}
                  >
                    <Download size={16} aria-hidden="true" />
                    {label}
                  </a>
                ))}
              </div>
            </section>
          ))}
        </div>
        <section className="start-host">
          <h2 id="server">Choose your server</h2>
          <p>
            Sign in or <a href="/machines">create an account</a> on <strong>opendesk.rip</strong>.
            To use <a href="/docs/self-hosting">your own server</a>, enter its HTTPS address before
            connecting. Sign in there and approve the computer. Then open the same server in your
            browser and <a href="/docs/setup#the-host-app">connect</a>.
          </p>
          <p>
            <a href={base + `opendesk-server-${version}.zip`}>Download the portable server (ZIP)</a>{" "}
            to run your own dashboard with Bun 1.4.4. Extract it into a private folder and follow
            the included README.
          </p>
          <h2>Stay up to date</h2>
          <p>
            On Windows, enable automatic updates in OpenDesk settings to install when idle. On Mac,
            you can turn on automatic checks. Install updates while at your Mac because you may need
            to sign in and grant permissions again. Both apps check opendesk.rip and verify the
            OpenDesk signature and GitHub download before installing.
          </p>
        </section>
      </main>
      <SiteFooter site={site} />
    </>
  );
}
