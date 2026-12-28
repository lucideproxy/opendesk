import type { Platform } from "@opendesk/protocol";
import type { KeyboardState, ModifierKey } from "@opendesk/react";
import {
  ArrowBigUp,
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  ArrowRightToLine,
  ArrowUp,
  ChevronUp,
  Command,
  Grid2x2,
  KeyboardOff,
  Option,
} from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { Button } from "@/components/ui/button";

type Key<Code extends string> = { code: Code; label: string; face: ReactNode };

const SHIFT: Key<ModifierKey> = {
  code: "ShiftLeft",
  label: "Shift",
  face: <ArrowBigUp aria-hidden="true" />,
};

const MAC_MODIFIERS: Key<ModifierKey>[] = [
  { code: "ControlLeft", label: "Control", face: <ChevronUp aria-hidden="true" /> },
  { code: "AltLeft", label: "Option", face: <Option aria-hidden="true" /> },
  SHIFT,
  { code: "MetaLeft", label: "Command", face: <Command aria-hidden="true" /> },
];

const PC_MODIFIERS: Key<ModifierKey>[] = [
  { code: "ControlLeft", label: "Control", face: "ctrl" },
  { code: "AltLeft", label: "Alt", face: "alt" },
  SHIFT,
  { code: "MetaLeft", label: "Windows key", face: <Grid2x2 aria-hidden="true" /> },
];

const ARROWS: Key<string>[] = [
  { code: "ArrowLeft", label: "Left", face: <ArrowLeft aria-hidden="true" /> },
  { code: "ArrowUp", label: "Up", face: <ArrowUp aria-hidden="true" /> },
  { code: "ArrowDown", label: "Down", face: <ArrowDown aria-hidden="true" /> },
  { code: "ArrowRight", label: "Right", face: <ArrowRight aria-hidden="true" /> },
];

type KeyRowProps = {
  platform: Platform;
  modifiers: KeyboardState["modifiers"];
  onPress: (code: string) => void;
  onModifier: (modifier: ModifierKey) => void;
  onClose: () => void;
};

type KeyButtonProps = ComponentProps<typeof Button> & { label: string; children: ReactNode };

function KeyButton({ label, ...rest }: KeyButtonProps) {
  return (
    <Button
      variant="ghost"
      aria-label={label}
      onMouseDown={(event) => event.preventDefault()}
      className="h-10 min-w-0 px-0 text-xs aria-pressed:bg-primary aria-pressed:text-primary-foreground"
      {...rest}
    />
  );
}

export function KeyRow({ platform, modifiers, onPress, onModifier, onClose }: KeyRowProps) {
  const modifierKeys = platform === "macos" ? MAC_MODIFIERS : PC_MODIFIERS;
  return (
    <div
      role="group"
      aria-label="Remote keys"
      className="z-20 grid shrink-0 auto-cols-fr grid-flow-col gap-0.5 border-t bg-popover p-1"
    >
      <KeyButton label="Escape" onClick={() => onPress("Escape")}>
        esc
      </KeyButton>
      <KeyButton label="Tab" onClick={() => onPress("Tab")}>
        <ArrowRightToLine aria-hidden="true" />
      </KeyButton>
      {modifierKeys.map(({ code, label, face }) => (
        <KeyButton
          key={code}
          label={label}
          aria-pressed={modifiers.includes(code)}
          onClick={() => onModifier(code)}
        >
          {face}
        </KeyButton>
      ))}
      {ARROWS.map(({ code, label, face }) => (
        <KeyButton key={code} label={label} onClick={() => onPress(code)}>
          {face}
        </KeyButton>
      ))}
      <KeyButton label="Hide keyboard" onClick={onClose}>
        <KeyboardOff aria-hidden="true" />
      </KeyButton>
    </div>
  );
}
