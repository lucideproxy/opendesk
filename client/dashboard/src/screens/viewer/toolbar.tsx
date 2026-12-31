import { RELEASE_KEYBOARD_SHORTCUT, type SoundState } from "@opendesk/react";
import { cn } from "cn";
import {
  ChartColumn,
  Eye,
  Maximize,
  Minimize,
  MousePointer2,
  Power,
  SlidersHorizontal,
  Volume2,
  VolumeX,
} from "lucide-react";
import { type MouseEvent, type Ref, type RefObject, useState } from "react";
import { flushSync } from "react-dom";
import { buttonVariants } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Link } from "../../components/link.tsx";
import { Status, type StatusTone } from "../../components/status.tsx";
import { HOME } from "../../lib/router.ts";
import { QualityPanel } from "./quality-panel.tsx";
import type { StreamChoice, StreamChoices } from "./stream-choices.ts";
import { GamepadTool, type GamepadToolProps } from "./gamepad-tool.tsx";
import { Tool } from "./tool.tsx";

export type ToolbarProps = {
  machineName: string;
  connection: string;
  tone: StatusTone;
  visible: boolean;
  stage: RefObject<HTMLElement | null>;
  exitRef: Ref<HTMLSpanElement>;
  viewOnly: boolean;
  canControl: boolean;
  sound: SoundState;
  choices: StreamChoices;
  qualityOpen: boolean;
  statsOpen: boolean;
  gamepad: Omit<GamepadToolProps, "stage" | "disabled" | "onDone">;
  fullscreen: { active: boolean; supported: boolean; toggle: () => void };
  onViewOnly: (viewOnly: boolean) => void;
  onChoose: (choice: StreamChoice, value: string) => void;
  onQuality: (open: boolean) => void;
  onPointerLock: () => void;
  onMute: (muted: boolean) => void;
  onStats: (open: boolean) => void;
  onDone: () => void;
};

export function Toolbar(props: ToolbarProps) {
  const { viewOnly, canControl, sound, statsOpen, fullscreen, onDone } = props;
  const watching = viewOnly || !canControl;
  const [qualityKeepsFocus, setQualityKeepsFocus] = useState(true);

  function returnToScreen() {
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    onDone();
  }

  function thenReturnToScreen(action: () => void) {
    return (event: MouseEvent) => {
      flushSync(action);
      if (event.detail > 0) returnToScreen();
    };
  }

  return (
    <div
      role="group"
      aria-label="Session controls"
      data-visible={props.visible}
      className={cn(
        "group absolute top-[max(0.5rem,env(safe-area-inset-top))] left-1/2 z-30 flex w-max max-w-[calc(100%-1rem)] -translate-x-1/2 flex-wrap items-center justify-center gap-x-3 gap-y-1 rounded-xl border bg-popover p-1.5 transition-[opacity,translate] duration-150",
        "data-[visible=false]:not-focus-within:pointer-events-none data-[visible=false]:not-focus-within:-translate-y-3 data-[visible=false]:not-focus-within:opacity-0",
      )}
    >
      <div className="flex items-center gap-3 px-2 max-md:basis-full max-md:justify-center">
        <strong className="max-w-48 truncate font-medium">{props.machineName}</strong>
        <Status tone={props.tone}>{props.connection}</Status>
      </div>
      <div className="flex flex-wrap items-center justify-center gap-1">
        <Tool
          icon={Eye}
          aria-pressed={watching}
          disabled={!canControl}
          onClick={thenReturnToScreen(() => props.onViewOnly(!viewOnly))}
        >
          View only
        </Tool>
        <Tool
          icon={MousePointer2}
          className="pointer-coarse:hidden"
          disabled={watching}
          title="Send mouse movement instead of position. Press Esc to release."
          onClick={props.onPointerLock}
        >
          Lock pointer
        </Tool>
        <GamepadTool
          {...props.gamepad}
          stage={props.stage}
          disabled={watching}
          onDone={returnToScreen}
        />
        {sound.available ? (
          <Tool
            icon={sound.muted ? VolumeX : Volume2}
            aria-pressed={!sound.muted}
            onClick={thenReturnToScreen(() => props.onMute(!sound.muted))}
          >
            Sound
          </Tool>
        ) : null}
        <Popover
          open={props.qualityOpen}
          onOpenChange={(open, { reason, event }) => {
            const closedByPointer = !open && reason === "trigger-press" && event.detail > 0;
            setQualityKeepsFocus(!closedByPointer);
            props.onQuality(open);
            if (closedByPointer) returnToScreen();
          }}
        >
          <PopoverTrigger render={<Tool icon={SlidersHorizontal}>Quality</Tool>} />
          <PopoverContent
            container={props.stage}
            aria-label="Quality"
            className="w-72 max-w-[calc(100vw-1rem)] max-h-[var(--available-height)] overflow-y-auto"
            sideOffset={14}
            finalFocus={qualityKeepsFocus}
          >
            <QualityPanel choices={props.choices} onChoose={props.onChoose} />
          </PopoverContent>
        </Popover>
        <Tool
          icon={ChartColumn}
          aria-pressed={statsOpen}
          onClick={thenReturnToScreen(() => props.onStats(!statsOpen))}
        >
          Stats
        </Tool>
        {fullscreen.supported ? (
          <Tool
            icon={fullscreen.active ? Minimize : Maximize}
            onClick={thenReturnToScreen(fullscreen.toggle)}
          >
            {fullscreen.active ? "Exit full screen" : "Full screen"}
          </Tool>
        ) : null}
        <span ref={props.exitRef}>
          <Link
            href={HOME}
            title="Disconnect"
            className={buttonVariants({ variant: "destructive", size: "sm" })}
          >
            <Power aria-hidden="true" />
            <span className="max-md:sr-only">Disconnect</span>
          </Link>
        </span>
      </div>
      <p className="hidden w-0 basis-full text-center text-xs text-muted-foreground md:group-focus-within:block">
        {RELEASE_KEYBOARD_SHORTCUT} moves the keyboard from the remote screen to these controls.
      </p>
    </div>
  );
}
