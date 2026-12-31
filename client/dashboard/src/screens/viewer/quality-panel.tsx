import { useId } from "react";
import { Label } from "@/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { STREAM_OPTIONS, type StreamChoice, type StreamChoices } from "./stream-choices.ts";

const ROWS: readonly { choice: StreamChoice; label: string }[] = [
  { choice: "mode", label: "Quality mode" },
  { choice: "resolution", label: "Resolution" },
  { choice: "frameRate", label: "Frame rate" },
  { choice: "bitrate", label: "Bitrate" },
  { choice: "scale", label: "Display" },
];

type QualityPanelProps = {
  choices: StreamChoices;
  onChoose: (choice: StreamChoice, value: string) => void;
};

export function QualityPanel({ choices, onChoose }: QualityPanelProps) {
  const id = useId();
  return (
    <div className="flex flex-col gap-2">
      {ROWS.map(({ choice, label }) => (
        <div key={choice} className="flex items-center justify-between gap-3">
          <Label htmlFor={`${id}-${choice}`}>{label}</Label>
          <NativeSelect
            size="sm"
            id={`${id}-${choice}`}
            className="w-32"
            value={choices[choice]}
            onChange={(event) => onChoose(choice, event.target.value)}
          >
            {STREAM_OPTIONS[choice].map((option) => (
              <NativeSelectOption key={option.value} value={option.value}>
                {option.label}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </div>
      ))}
      <p className="text-xs text-muted-foreground">
        {choices.mode === "auto"
          ? "Auto adjusts stream limits as conditions change. Editing a limit switches to manual."
          : "These are upper limits. The stream may use less."}
      </p>
      {choices.resolution === "native" ? (
        <p className="text-xs text-muted-foreground">
          Native uses the host display size up to 8.3 megapixels (4K), with at most 4096 pixels on
          either side.
        </p>
      ) : null}
      {choices.scale === "fill" ? (
        <p className="text-xs text-muted-foreground">
          Fill crops the edges. Choose Fit to see the whole desktop.
        </p>
      ) : null}
    </div>
  );
}
