import { Laptop, Monitor, Plus } from "lucide-react";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandShortcut,
} from "@/components/ui/command";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { hardware } from "../../lib/hardware.ts";
import { useMachines } from "../../lib/machines.tsx";
import { presence } from "../../lib/presence.ts";
import { HOME, navigate } from "../../lib/router.ts";
import { SECTIONS } from "./sections.ts";

type QuickSwitcherProps = { open: boolean; onOpenChange: (open: boolean) => void };

const PAGES = [...SECTIONS, { href: "/add", label: "Add a computer", icon: Plus }];

export function QuickSwitcher({ open, onOpenChange }: QuickSwitcherProps) {
  const machines = useMachines().data ?? [];

  function go(href: string) {
    onOpenChange(false);
    navigate(href);
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent showCloseButton={false} className="top-1/4 translate-y-0 p-0">
        <DialogTitle className="sr-only">Search</DialogTitle>
        <Command>
          <CommandInput placeholder="Search" aria-label="Search machines and pages" />
          <CommandList>
            <CommandEmpty>No results</CommandEmpty>
            {machines.length ? (
              <CommandGroup heading="Machines">
                {machines.map((machine) => (
                  <CommandItem
                    key={machine.id}
                    value={machine.id}
                    keywords={[machine.name, hardware(machine).label, machine.formFactor ?? ""]}
                    onSelect={() => go(machine.online ? `/connect/${machine.id}` : HOME)}
                  >
                    {machine.formFactor === "laptop" ? (
                      <Laptop aria-hidden="true" />
                    ) : (
                      <Monitor aria-hidden="true" />
                    )}
                    {machine.name}
                    <CommandShortcut className="tracking-normal">
                      {presence(machine)}
                    </CommandShortcut>
                  </CommandItem>
                ))}
              </CommandGroup>
            ) : null}
            <CommandGroup heading="Pages">
              {PAGES.map(({ href, label, icon: Icon }) => (
                <CommandItem key={href} value={label} onSelect={() => go(href)}>
                  <Icon aria-hidden="true" />
                  {label}
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </DialogContent>
    </Dialog>
  );
}
