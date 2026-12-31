import { MachineName, ServerConfig } from "@opendesk/protocol";
import { is, nullable, object } from "valibot";
import { openDevice } from "../device/device.ts";
import { OpenDeskError } from "../errors.ts";
import { serverEndpoint } from "../server-url.ts";
import { type Account, AccountUser, SignedInAccount } from "./account.ts";
import { AccountApi, type Fetch, type RequestOptions } from "./api.ts";

export type AccountClientOptions = {
  serverUrl: string | URL;
  label: string;
  fetch?: Fetch | undefined;
};

export type Credentials = { email: string; password: string; turnstileToken?: string | undefined };

export interface AccountClient {
  getServerConfig(options?: RequestOptions): Promise<ServerConfig>;
  signIn(credentials: Credentials, options?: RequestOptions): Promise<Account>;
  getAccount(options?: RequestOptions): Promise<Account | null>;
}

const SignedIn = object({ user: AccountUser });

export class ServerAccountClient implements AccountClient {
  constructor(
    private readonly api: AccountApi,
    private readonly label: string,
    private readonly open: typeof openDevice,
  ) {}

  getServerConfig(options: RequestOptions = {}): Promise<ServerConfig> {
    return this.api.request({
      method: "GET",
      path: "api/config",
      schema: ServerConfig,
      options,
    });
  }

  async signIn(
    { email, password, turnstileToken }: Credentials,
    options: RequestOptions = {},
  ): Promise<Account> {
    const { user } = await this.api.request({
      method: "POST",
      path: "api/auth/sign-in/email",
      turnstileToken,
      body: { email, password },
      schema: SignedIn,
      options,
    });
    return this.accountOf(user);
  }

  async getAccount(options: RequestOptions = {}): Promise<Account | null> {
    const session = await this.api.request({
      method: "GET",
      path: "api/auth/get-session",
      schema: nullable(SignedIn),
      options,
    });
    return session && this.accountOf(session.user);
  }

  private accountOf(user: AccountUser): Account {
    return new SignedInAccount(Object.freeze(user), this.api, this.label, this.open);
  }
}

export function createAccountClient(options: AccountClientOptions): AccountClient {
  const { serverUrl, label } = options;
  const send: Fetch = options.fetch ?? ((url, init) => fetch(url, init));
  if (!is(MachineName, label)) {
    throw new OpenDeskError("invalid-options", "label must have 1 to 64 characters");
  }
  const api = new AccountApi(serverEndpoint(serverUrl, ""), send);
  return new ServerAccountClient(api, label, openDevice);
}
