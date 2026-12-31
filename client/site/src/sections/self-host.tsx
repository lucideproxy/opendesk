import { Cloud, Server } from "lucide-react";
import type { SiteConfig } from "../../site.config.ts";
import { Card } from "../components/card.tsx";
import { CommandBlock } from "../components/command-block.tsx";
import { GuideLinks } from "../components/guide-links.tsx";

export function SelfHost({ site }: { site: SiteConfig }) {
  const guides = [
    {
      href: `${site.githubUrl}/blob/main/docs/self-hosting.md`,
      label: "Docker guide",
      icon: Server,
    },
    {
      href: `${site.githubUrl}/blob/main/docs/setup.md#hosted-on-cloudflare`,
      label: "Cloudflare guide",
      icon: Cloud,
    },
  ];
  return (
    <Card
      id="self-host"
      title="Host it yourself"
      line="On your own server or your own Cloudflare account"
    >
      <div className="card-code">
        <CommandBlock
          id="setup"
          commands={`git clone ${site.githubUrl}\ncd opendesk/deploy\nsh setup.sh`}
          copyLabel="Copy the setup commands"
        />
        <p>Set your domain in .env, then start it</p>
        <CommandBlock
          id="start"
          commands="docker compose up -d --build"
          copyLabel="Copy the start command"
        />
      </div>
      <GuideLinks guides={guides} />
    </Card>
  );
}
