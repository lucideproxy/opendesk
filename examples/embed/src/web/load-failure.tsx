type LoadFailureProps = { message: string; onRetry: () => void };

export function LoadFailure({ message, onRetry }: LoadFailureProps) {
  return (
    <div role="alert">
      <p>{message}</p>
      <button type="button" onClick={onRetry}>
        Try again
      </button>
    </div>
  );
}
