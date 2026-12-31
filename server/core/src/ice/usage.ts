export type RelayUsage = {
  readonly reserveCredentialLifetime?: boolean;
  reserve(accountHash: string, seconds: number, at: Date): Promise<boolean>;
  giveBack(accountHash: string, seconds: number, at: Date): Promise<void>;
};
