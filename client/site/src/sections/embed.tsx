import { AppWindow, BookOpen } from "lucide-react";
import type { SiteConfig } from "../../site.config.ts";
import { Card } from "../components/card.tsx";
import { CodeBlock } from "../components/code-block.tsx";
import { GuideLinks } from "../components/guide-links.tsx";
import { PAGE_SAMPLE } from "../embed/samples.ts";

export function Embed({ site }: { site: SiteConfig }) {
  const guides = [
    {
      href: "/docs/embedding",
      label: "Embedding guide",
      icon: BookOpen,
    },
    {
      href: `${site.githubUrl}/tree/main/examples/embed`,
      label: "Example app",
      icon: AppWindow,
    },
  ];
  return (
    <Card
      id="embed"
      title="Put it in your product"
      line="A React component that works with your own accounts"
    >
      <div className="card-code">
        <CodeBlock code={PAGE_SAMPLE} />
      </div>
      <GuideLinks guides={guides} />
    </Card>
  );
}
