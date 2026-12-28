import { useState } from "react";
import { failureText } from "./failure-text.ts";

export function useTask() {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  function run(work: () => Promise<void>): void {
    setPending(true);
    setError(null);
    work()
      .catch((cause: unknown) => setError(failureText(cause)))
      .finally(() => setPending(false));
  }

  return { pending, error, run };
}
