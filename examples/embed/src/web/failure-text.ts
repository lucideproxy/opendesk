export function failureText(cause: unknown): string {
  return cause instanceof Error ? cause.message : "Something went wrong";
}
