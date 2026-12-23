import { buttonClass } from "@dididesk/ui";
import type { LucideIcon } from "lucide-react";

type Guide = { href: string; label: string; icon: LucideIcon };

export function GuideLinks({ guides }: { guides: readonly Guide[] }) {
  return (
    <ul className="guide-links">
      {guides.map(({ href, label, icon: Icon }) => (
        <li key={href}>
          <a href={href} className={buttonClass({ variant: "secondary", size: "sm" })}>
            <Icon size={16} aria-hidden="true" />
            {label}
          </a>
        </li>
      ))}
    </ul>
  );
}
