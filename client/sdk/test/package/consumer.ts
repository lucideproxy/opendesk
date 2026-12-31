import { connect, type SessionState } from "@opendesk/client";
import {
  type Account,
  createAccountClient,
  type Fetch,
  type Machine,
  OpenDeskError,
  type ServerConfig,
} from "@opendesk/client/account";
import { openDevice } from "@opendesk/client/device";
import { claimPairing } from "@opendesk/client/pairing";
import { prepareProjectPairing, type ProjectPairing, signGrant } from "@opendesk/client/server";

const user = { id: "user-1", name: "Ada", email: "ada@example.com" };
const transport: Fetch = (url) =>
  Promise.resolve(
    url.pathname === "/api/machines"
      ? Response.json(
          { error: { code: "unauthorized", message: "sign in first" } },
          { status: 401 },
        )
      : Response.json({ user }),
  );

const client = createAccountClient({
  serverUrl: "https://desk.example.com",
  label: "Packed viewer",
  fetch: transport,
});

export const readConfig = (): Promise<ServerConfig> => client.getServerConfig();

export function open(account: Account, machine: Machine, video: HTMLVideoElement): SessionState {
  return account.connect(machine, { video, input: null, viewOnly: true }).state;
}

export const confirm = (pairing: ProjectPairing, key: string) =>
  pairing.claim({ key, kind: "project" });

const account = await client.signIn({ email: user.email, password: "correct horse" });
const failure = await account.listMachines().catch((error: unknown) => error);
const code = failure instanceof OpenDeskError ? failure.code : "none";
const kinds = [connect, openDevice, claimPairing, prepareProjectPairing, signGrant].map(
  (value) => typeof value,
);
console.log([account.user.name, code, ...kinds].join(" "));
