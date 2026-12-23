import type { Machine } from "@dididesk/protocol";
import { DitherCanvas } from "@dididesk/ui";
import { cn } from "cn";
import { Ellipsis, Info, Pencil, Trash2, Unplug } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { ItemActions, ItemContent, ItemTitle } from "@/components/ui/item";
import { Status } from "../../components/status.tsx";
import { presence } from "../../lib/presence.ts";
import { ConnectAction } from "./connect-action.tsx";

export type MachineTask = "rename" | "details" | "disconnect" | "remove";

type MachineCardProps = {
  machine: Machine;
  authorized: boolean;
  onPick: (task: MachineTask) => void;
};

function MachineMenu({ machine, onPick }: Omit<MachineCardProps, "authorized">) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon" aria-label={`More for ${machine.name}`} />}
      >
        <Ellipsis aria-hidden="true" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-48">
        <DropdownMenuItem onClick={() => onPick("rename")}>
          <Pencil aria-hidden="true" />
          Rename
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => onPick("details")}>
          <Info aria-hidden="true" />
          Details
        </DropdownMenuItem>
        {machine.online ? (
          <DropdownMenuItem onClick={() => onPick("disconnect")}>
            <Unplug aria-hidden="true" />
            Disconnect everyone
          </DropdownMenuItem>
        ) : null}
        <DropdownMenuSeparator />
        <DropdownMenuItem variant="destructive" onClick={() => onPick("remove")}>
          <Trash2 aria-hidden="true" />
          Remove
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function MachineCard({ machine, authorized, onPick }: MachineCardProps) {
  return (
    <li>
      <Card className="gap-0 py-0">
        <DitherCanvas
          scene="desk"
          seed={machine.id}
          still={!machine.online}
          className={cn("h-40 border-b", !machine.online && "opacity-50 grayscale")}
        />
        <div className="flex items-center gap-4 p-4">
          <ItemContent className="min-w-0">
            <ItemTitle className="block w-full truncate">
              <h2 className="truncate">{machine.name}</h2>
            </ItemTitle>
            <Status tone={machine.online ? "ok" : "idle"} className="text-xs">
              {presence(machine)}
            </Status>
          </ItemContent>
          <ItemActions>
            <ConnectAction machine={machine} authorized={authorized} />
            <MachineMenu machine={machine} onPick={onPick} />
          </ItemActions>
        </div>
      </Card>
    </li>
  );
}
