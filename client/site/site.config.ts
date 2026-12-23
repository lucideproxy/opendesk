export type SiteConfig = {
  name: string;
  domain: string;
  origin: string;
  githubUrl: string;
  dashboardUrl: string;
};

type Environment = Record<string, string | undefined>;

const GITHUB_URL = "https://github.com/lucideproxy/opendesk";
const PLACEHOLDER_DOMAIN = "opendesk.example";
const DOMAIN = /^(?=.{4,253}$)([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$/;

function readDomain(environment: Environment, production: boolean): string {
  const domain = environment.DIDIDESK_SITE_DOMAIN;
  if (!domain) {
    if (!production) return PLACEHOLDER_DOMAIN;
    throw new Error(
      "DIDIDESK_SITE_DOMAIN is not set. Set it to the domain this page will be served from, for example DIDIDESK_SITE_DOMAIN=example.com bun run build",
    );
  }
  if (!DOMAIN.test(domain)) {
    throw new Error(
      `DIDIDESK_SITE_DOMAIN must be a bare domain in lowercase, such as example.com, but it is "${domain}"`,
    );
  }
  return domain;
}

function readDashboardUrl(environment: Environment, domain: string): string {
  const url = environment.DIDIDESK_DASHBOARD_URL;
  if (!url) return `https://${domain}/machines`;
  if (!URL.canParse(url) || new URL(url).protocol !== "https:") {
    throw new Error(`DIDIDESK_DASHBOARD_URL must be an https URL, but it is "${url}"`);
  }
  return url;
}

export function readSiteConfig(environment: Environment, production: boolean): SiteConfig {
  const domain = readDomain(environment, production);
  return {
    name: "Dididesk",
    domain,
    origin: `https://${domain}`,
    githubUrl: GITHUB_URL,
    dashboardUrl: readDashboardUrl(environment, domain),
  };
}
