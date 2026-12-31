export type WorkerEnvironment = Env & {
  COTURN_SECRET?: string;
  SITE?: Fetcher;
  RELAY_ABUSE_PROTECTION?: string;
  TURNSTILE_SITE_KEY?: string;
  TURNSTILE_SECRET?: string;
  TURN_ANALYTICS_TOKEN?: string;
  TURN_ANALYTICS_ACCOUNT_ID?: string;
};
