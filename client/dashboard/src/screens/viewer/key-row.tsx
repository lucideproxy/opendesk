import type { KeyboardState, ModifierKey } from "@dididesk/react";
import {
  ArrowBigUp,
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  ArrowRightToLine,
  ArrowUp,
  ChevronUp,
  Command,
  KeyboardOff,
  type LucideIcon,
  Option,
} from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { Button } from "@/components/ui/button";

type Key<Code extends string> = { code: Code; label: string; icon: LucideIcon };

const MODIFIERS: Key<ModifierKey>[] = [
  { code: "ControlLeft", label: "Control", icon: ChevronUp },
  { code: "AltLeft", label: "Option", icon: Option },
  { code: "ShiftLeft", label: "Shift", icon: ArrowBigUp },
  { code: "MetaLeft", label: "Command", icon: Command },
];

const ARROWS: Key<string>[] = [
  { code: "ArrowLeft", label: "Left", icon: ArrowLeft },
  { code: "ArrowUp", label: "Up", icon: ArrowUp },
  { code: "ArrowDown", label: "Down", icon: ArrowDown },
  { code: "ArrowRight", label: "Right", icon: ArrowRight },
];

type KeyRowProps = {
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

export function KeyRow({ modifiers, onPress, onModifier, onClose }: KeyRowProps) {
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
      {MODIFIERS.map(({ code, label, icon: Icon }) => (
        <KeyButton
          key={code}
          label={label}
          aria-pressed={modifiers.includes(code)}
          onClick={() => onModifier(code)}
        >
          <Icon aria-hidden="true" />
        </KeyButton>
      ))}
      {ARROWS.map(({ code, label, icon: Icon }) => (
        <KeyButton key={code} label={label} onClick={() => onPress(code)}>
          <Icon aria-hidden="true" />
        </KeyButton>
      ))}
      <KeyButton label="Hide keyboard" onClick={onClose}>
        <KeyboardOff aria-hidden="true" />
      </KeyButton>
    </div>
  );
}
