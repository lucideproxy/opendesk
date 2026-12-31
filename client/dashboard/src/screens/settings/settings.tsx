import { Page } from "../../components/page.tsx";
import type { Login } from "../../sdk.ts";
import { Account } from "./account.tsx";
import { Devices } from "./devices.tsx";
import { Projects } from "./projects.tsx";
import { RelayUsage } from "./relay-usage.tsx";

type SettingsProps = {
  relayMetered: boolean;
  login: Login;
  email: string;
  onSignOut: () => Promise<void>;
};

export function Settings({ relayMetered, login, email, onSignOut }: SettingsProps) {
  return (
    <Page title="Settings">
      <Account userId={login.userId} email={email} />
      {relayMetered ? <RelayUsage userId={login.userId} /> : null}
      <Devices login={login} onSignOut={onSignOut} />
      <Projects userId={login.userId} />
    </Page>
  );
}
