import { cn } from "cn";
import { CircleHelp, CircleUser, LogOut, Search } from "lucide-react";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useBranding } from "../../lib/branding.tsx";
import { HOME } from "../../lib/router.ts";
import { BrandMark } from "../brand-mark.tsx";
import { HelpLink } from "../help-link.tsx";
import { Link } from "../link.tsx";
import { SECTIONS } from "./sections.ts";

export type HeaderProps = {
  name: string;
  email: string;
  pathname: string;
  onSignOut: () => void;
  onSearch: () => void;
};

function AccountMenu({ email, onSignOut }: Pick<HeaderProps, "email" | "onSignOut">) {
  const { helpUrl } = useBranding();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label="Account" />}>
        <CircleUser aria-hidden="true" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuGroup>
          <DropdownMenuLabel className="truncate">{email}</DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        {helpUrl ? (
          <DropdownMenuItem render={<HelpLink />}>
            <CircleHelp aria-hidden="true" />
            Help
          </DropdownMenuItem>
        ) : null}
        <DropdownMenuItem onClick={onSignOut}>
          <LogOut aria-hidden="true" />
          Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function Header({ name, email, pathname, onSignOut, onSearch }: HeaderProps) {
  return (
    <header className="border-b">
      <div className="mx-auto flex h-14 w-full max-w-3xl items-center gap-1 px-4">
        <Link href={HOME} className="mr-4 flex items-center gap-2 font-semibold max-sm:mr-1">
          <BrandMark className="h-5" />
          <span className="max-sm:sr-only">{name}</span>
        </Link>
        <nav aria-label="Main" className="flex gap-1">
          {SECTIONS.map(({ href, label, icon: Icon }) => (
            <Link
              key={href}
              title={label}
              href={href}
              aria-current={pathname === href ? "page" : undefined}
              className={cn(
                buttonVariants({ variant: "ghost" }),
                "text-muted-foreground aria-[current=page]:bg-muted aria-[current=page]:text-foreground",
              )}
            >
              <Icon aria-hidden="true" />
              <span className="max-sm:sr-only">{label}</span>
            </Link>
          ))}
        </nav>
        <div className="ml-auto flex gap-1">
          <Button variant="ghost" size="icon" aria-label="Search" onClick={onSearch}>
            <Search aria-hidden="true" />
          </Button>
          <AccountMenu email={email} onSignOut={onSignOut} />
        </div>
      </div>
    </header>
  );
}
