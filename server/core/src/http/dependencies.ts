import type { PasswordHasher } from "../auth/passwords.ts";
import type { Mailer } from "../mail/mailer.ts";
import type { RoomDependencies } from "../signaling/services.ts";
import type { SignalingHub } from "../signaling/hub.ts";
import type { BrandAssets } from "./routes/branding.ts";

export type AppDependencies = RoomDependencies & {
  hub: SignalingHub;
  passwords: PasswordHasher;
  mailer: Mailer | null;
  clientAddress: (request: Request) => string;
  dashboard: (request: Request) => Promise<Response>;
  brandAssets?: BrandAssets;
  relayProtection?: boolean;
  turnstile?:
    | {
        siteKey: string;
        origin: string;
        verify: (action: "login" | "signup", token: string, address: string) => Promise<boolean>;
      }
    | undefined;
  turnUsage?:
    | ((
        userHash: string,
        now: Date,
      ) => Promise<{ ingressBytes: number; egressBytes: number; from: string; to: string } | null>)
    | undefined;
};
