import type { GamepadMode, GamepadReport } from "@opendesk/react";
import { Gamepad2 } from "lucide-react";
import { type RefObject, useId, useState } from "react";
import { Label } from "@/components/ui/label";
import {
  NativeSelect,
  NativeSelectOptGroup,
  NativeSelectOption,
} from "@/components/ui/native-select";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { describeGamepad, modeGroups } from "./gamepad-copy.ts";
import { Tool } from "./tool.tsx";

const OFF = "off";

export type GamepadToolProps = {
  machineName: string;
  platform: string;
  mode: GamepadMode | null;
  report: GamepadReport | null;
  open: boolean;
  stage: RefObject<HTMLElement | null>;
  disabled: boolean;
  onMode: (mode: GamepadMode | null) => void;
  onOpen: (open: boolean) => void;
  onDone: () => void;
};

export function GamepadTool(props: GamepadToolProps) {
  const { machineName, platform, mode, report, open, stage, disabled } = props;
  const { onMode, onOpen, onDone } = props;
  const id = useId();
  const [keepsFocus, setKeepsFocus] = useState(true);
  const groups = modeGroups(platform);

  function choose(value: string) {
    const options = groups.flatMap((group) => group.options);
    onMode(options.find((option) => option.value === value)?.value ?? null);
  }

  return (
    <Popover
      open={open && !disabled}
      onOpenChange={(next, { reason, event }) => {
        const closedByPointer = !next && reason === "trigger-press" && event.detail > 0;
        setKeepsFocus(!closedByPointer);
        onOpen(next);
        if (closedByPointer) onDone();
      }}
    >
      <PopoverTrigger
        disabled={disabled}
        render={
          <Tool icon={Gamepad2} aria-pressed={mode !== null && !disabled}>
            Controller
          </Tool>
        }
      />
      <PopoverContent
        container={stage}
        aria-label="Controller"
        className="flex w-72 max-w-[calc(100vw-1rem)] flex-col gap-2"
        sideOffset={14}
        finalFocus={keepsFocus}
      >
        <div className="flex items-center justify-between gap-3">
          <Label htmlFor={id}>Send as</Label>
          <NativeSelect
            size="sm"
            id={id}
            className="w-44"
            value={mode ?? OFF}
            onChange={(event) => choose(event.target.value)}
          >
            <NativeSelectOption value={OFF}>Off</NativeSelectOption>
            {groups.map((group) => (
              <NativeSelectOptGroup key={group.label} label={group.label}>
                {group.options.map((option) => (
                  <NativeSelectOption key={option.value} value={option.value}>
                    {option.label}
                  </NativeSelectOption>
                ))}
              </NativeSelectOptGroup>
            ))}
          </NativeSelect>
        </div>
        {mode !== null && report?.mode === mode ? (
          <p role="status" className="text-xs text-muted-foreground">
            {describeGamepad(report, machineName)}
          </p>
        ) : null}
      </PopoverContent>
    </Popover>
  );
}
