import { Page } from "../../components/page.tsx";
import type { Login } from "../../sdk.ts";
import { Account } from "./account.tsx";
import { Devices } from "./devices.tsx";
import { Projects } from "./projects.tsx";

type SettingsProps = { login: Login; email: string; onSignOut: () => Promise<void> };

export function Settings({ login, email, onSignOut }: SettingsProps) {
  return (
    <Page title="Settings">
      <Account email={email} />
      <Devices login={login} onSignOut={onSignOut} />
      <Projects userId={login.userId} />
    </Page>
  );
}
