export function FingerprintField({ fingerprint }: { fingerprint: string }) {
  return (
    <div className="grid gap-1 rounded-lg border px-3 py-2.5">
      <code className="font-mono wrap-anywhere">{fingerprint}</code>
      <p className="text-xs text-muted-foreground">
        This browser&apos;s fingerprint. OpenDesk settings there should show the same one.
      </p>
    </div>
  );
}
