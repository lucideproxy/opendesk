export type RelayUsage = {
  readonly reserveCredentialLifetime?: boolean;
  periodStart(at: Date): number;
  reserve(
    accountHash: string,
    seconds: number,
    at: Date,
    guardKeys?: string[] | null,
  ): Promise<boolean>;
  recordOverdue(
    accountHash: string,
    seconds: number,
    at: Date,
    guardKeys?: string[] | null,
  ): Promise<void>;
  giveBack(
    accountHash: string,
    seconds: number,
    at: Date,
    guardKeys?: string[] | null,
  ): Promise<void>;
};
