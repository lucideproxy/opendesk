import type { Machine } from "@opendesk/protocol";
import { DitherCanvas, type DitherScene } from "@opendesk/ui";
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
import { accentVariables } from "../../lib/accent.ts";
import { useBranding } from "../../lib/branding.tsx";
import { hardware } from "../../lib/hardware.ts";
import { presence } from "../../lib/presence.ts";
import { ConnectAction } from "./connect-action.tsx";

export type MachineTask = "rename" | "details" | "disconnect" | "remove";

const COLORS: Partial<Record<DitherScene, ReturnType<typeof accentVariables>>> = {
  laptop: accentVariables("#426aff"),
  "all-in-one": accentVariables("#a250db"),
  mini: accentVariables("#5360ea"),
  studio: accentVariables("#9052fa"),
};

type MachineCardProps = {
  machine: Machine;
  onPick: (task: MachineTask) => void;
};

function MachineMenu({ machine, onPick }: MachineCardProps) {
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

export function MachineCard({ machine, onPick }: MachineCardProps) {
  const { scene, label } = hardware(machine);
  const { accent } = useBranding();
  return (
    <li>
      <Card className="gap-0 py-0">
        <DitherCanvas
          scene={scene}
          label={label}
          title={label}
          style={accent ? undefined : COLORS[scene]}
          cell={scene === "desk" ? 3 : 2.25}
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
            <ConnectAction machine={machine} />
            <MachineMenu machine={machine} onPick={onPick} />
          </ItemActions>
        </div>
      </Card>
    </li>
  );
}
