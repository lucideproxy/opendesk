import { RELEASE_KEYBOARD_SHORTCUT } from "@dididesk/react";
import { cn } from "cn";
import {
  ChartColumn,
  Eye,
  type LucideIcon,
  Maximize,
  Minimize,
  MousePointer2,
  Power,
} from "lucide-react";
import type { ComponentProps, MouseEvent, Ref } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Link } from "../../components/link.tsx";
import { Status, type StatusTone } from "../../components/status.tsx";
import { HOME } from "../../lib/router.ts";
import { isQuality, QUALITIES, type Quality } from "./quality.ts";

export type ToolbarProps = {
  machineName: string;
  connection: string;
  tone: StatusTone;
  visible: boolean;
  exitRef: Ref<HTMLSpanElement>;
  viewOnly: boolean;
  canControl: boolean;
  quality: Quality;
  statsOpen: boolean;
  fullscreen: { active: boolean; supported: boolean; toggle: () => void };
  onViewOnly: (viewOnly: boolean) => void;
  onQuality: (quality: Quality) => void;
  onPointerLock: () => void;
  onStats: (open: boolean) => void;
  onDone: () => void;
};

type ToolProps = Omit<ComponentProps<typeof Button>, "className"> & {
  icon: LucideIcon;
  className?: string;
  children: string;
};

function Tool({ icon: Icon, className, children, ...rest }: ToolProps) {
  return (
    <Button
      variant="ghost"
      size="sm"
      className={cn("aria-pressed:bg-muted", className)}
      title={children}
      {...rest}
    >
      <Icon aria-hidden="true" />
      <span className="max-md:sr-only">{children}</span>
    </Button>
  );
}

export function Toolbar(props: ToolbarProps) {
  const { viewOnly, canControl, statsOpen, fullscreen, onDone } = props;
  const watching = viewOnly || !canControl;

  function thenReturnToScreen(action: () => void) {
    return (event: MouseEvent) => {
      action();
      if (event.detail > 0) onDone();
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
        <NativeSelect
          size="sm"
          aria-label="Quality limit"
          value={props.quality}
          onChange={(event) => {
            if (isQuality(event.target.value)) props.onQuality(event.target.value);
          }}
        >
          {Object.entries(QUALITIES).map(([value, { label }]) => (
            <NativeSelectOption key={value} value={value}>
              {label}
            </NativeSelectOption>
          ))}
        </NativeSelect>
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
