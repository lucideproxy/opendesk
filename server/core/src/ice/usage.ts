export type RelayUsage = {
  readonly reserveCredentialLifetime?: boolean;
  reserve(accountHash: string, seconds: number, at: Date): Promise<boolean>;
  recordOverdue(accountHash: string, seconds: number, at: Date): Promise<void>;
  giveBack(accountHash: string, seconds: number, at: Date): Promise<void>;
};
