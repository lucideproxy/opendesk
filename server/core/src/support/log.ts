export type SecurityEventEntry = {
  level: "info";
  message: "security event";
  at: string;
  event: string;
  outcome?: string | undefined;
  route?: string | undefined;
  suppressed?: string;
  userHash?: string | undefined;
  accountHash?: string | undefined;
  ip?: string | undefined;
};
export type OperationalEntry = {
  level: "error" | "warn";
  message: string;
  error?: string;
  route?: string;
  machineId?: string;
};
export type LogEntry = OperationalEntry | SecurityEventEntry;
export type Log = (entry: LogEntry) => void;

export function withoutQueryParameters(message: string): string {
  return message.split("\nparams:")[0] ?? "";
}

function causeOf(error: Error): string {
  return error.cause instanceof Error ? ` (${describeError(error.cause)})` : "";
}

export function describeError(error: unknown): string {
  if (!(error instanceof Error)) return "unknown error";
  return `${error.name}: ${withoutQueryParameters(error.message)}${causeOf(error)}`;
}

export const jsonLog: Log = (entry) => {
  console[entry.level](JSON.stringify(entry));
};
