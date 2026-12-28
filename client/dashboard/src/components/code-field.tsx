import { useLayoutEffect, useRef, useState } from "react";
import { formatCodeInput } from "../lib/code-input.ts";
import { TextField } from "./text-field.tsx";

type CodeFieldProps = {
  label: string;
  placeholder: string;
  error: string | null;
  value: string;
  onChange: (value: string) => void;
};

export function CodeField({ label, placeholder, error, value, onChange }: CodeFieldProps) {
  const input = useRef<HTMLInputElement>(null);
  const [caret, setCaret] = useState<{ position: number } | null>(null);

  useLayoutEffect(() => {
    if (caret) input.current?.setSelectionRange(caret.position, caret.position);
  }, [caret]);

  return (
    <TextField
      ref={input}
      label={label}
      error={error}
      className="h-10 text-center font-mono max-sm:px-1"
      placeholder={placeholder}
      value={value}
      autoComplete="off"
      autoCapitalize="characters"
      autoCorrect="off"
      spellCheck={false}
      onChange={(event) => {
        const { value: raw, selectionStart } = event.target;
        const edit = formatCodeInput(raw, selectionStart ?? raw.length);
        setCaret({ position: edit.caret });
        onChange(edit.value);
      }}
    />
  );
}
