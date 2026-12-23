import type { ServerConfig } from "@dididesk/protocol";
import { useEffect, useState } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { auth, expectAuth } from "./api/auth.ts";
import { getServerConfig } from "./api/config.ts";
import { Link } from "./components/link.tsx";
import { ErrorNotice, Loading } from "./components/notice.tsx";
import { CenteredCard, CenteredPage, Standalone } from "./components/page.tsx";
import { AppShell } from "./components/shell/app-shell.tsx";
import { MachinesProvider, useMachines } from "./lib/machines.tsx";
import { HOME, matchPage, navigate, type Page, usePathname } from "./lib/router.ts";
import { useResource } from "./lib/use-resource.ts";
import { useTask } from "./lib/use-task.ts";
import { Authorize } from "./screens/authorize.tsx";
import { Machines } from "./screens/machines/machines.tsx";
import { Pair } from "./screens/pair.tsx";
import { ResetPassword } from "./screens/reset-password.tsx";
import { Settings } from "./screens/settings/settings.tsx";
import { SignIn } from "./screens/sign-in.tsx";
import { VerifyEmail } from "./screens/verify-email.tsx";
import { Viewer } from "./screens/viewer/viewer.tsx";

const TITLES: Record<Page["name"], string> = {
  machines: "Machines",
  pair: "Pair a machine",
  settings: "Settings",
  "reset-password": "Choose a new password",
  "verify-email": "Confirm your email",
  authorize: "Authorize this browser",
  viewer: "Remote screen",
  "not-found": "Page not found",
};

const OPEN_TO_EVERYONE: readonly Page["name"][] = ["reset-password", "verify-email"];

type User = { id: string; email: string };
type SignedInProps = { config: ServerConfig; user: User; onSignedOut: () => Promise<void> };

function PairScreen({ userId }: { userId: string }) {
  const { reload } = useMachines();
  return <Pair userId={userId} onPaired={() => void reload()} />;
}

function SignedIn({ config, user, onSignedOut }: SignedInProps) {
  const pathname = usePathname();
  const page = matchPage(pathname);
  const signOut = useTask();
  const leave = () =>
    void signOut.run(async () => {
      await expectAuth(auth.signOut());
      await onSignedOut();
    });

  if (page.name === "viewer") {
    return (
      <Viewer
        key={page.machineId}
        machineId={page.machineId}
        userId={user.id}
        routes={config.routes}
      />
    );
  }

  return (
    <MachinesProvider userId={user.id}>
      <AppShell name={config.name} email={user.email} pathname={pathname} onSignOut={leave}>
        {signOut.error ? (
          <div className="mx-auto w-full max-w-3xl px-4 pt-4">
            <ErrorNotice message={signOut.error} />
          </div>
        ) : null}
        {page.name === "machines" ? <Machines userId={user.id} /> : null}
        {page.name === "pair" ? <PairScreen userId={user.id} /> : null}
        {page.name === "authorize" ? (
          <Authorize key={page.machineId} machineId={page.machineId} userId={user.id} />
        ) : null}
        {page.name === "settings" ? <Settings userId={user.id} email={user.email} /> : null}
        {page.name === "not-found" ? (
          <CenteredPage>
            <CenteredCard scene="horizon" title="Page not found">
              <Link href={HOME} className={buttonVariants()}>
                Go to your machines
              </Link>
            </CenteredCard>
          </CenteredPage>
        ) : null}
      </AppShell>
    </MachinesProvider>
  );
}

export function App() {
  const session = auth.useSession();
  const [sessionKnown, setSessionKnown] = useState(false);
  const config = useResource(getServerConfig);
  const page = matchPage(usePathname()).name;
  const name = config.data?.name ?? "Dididesk";

  useEffect(() => {
    const title = session.data || OPEN_TO_EVERYONE.includes(page) ? TITLES[page] : "Sign in";
    document.title = `${title} - ${name}`;
  }, [name, page, session.data]);

  if (!sessionKnown && !session.isPending) setSessionKnown(true);

  if (config.error) {
    return (
      <Standalone>
        <CenteredCard scene="horizon" title="Can't load Dididesk" description={config.error}>
          <Button onClick={() => window.location.reload()}>Try again</Button>
        </CenteredCard>
      </Standalone>
    );
  }
  if (!config.data || (!session.data && !sessionKnown)) {
    return (
      <Standalone>
        <Loading label="Loading" />
      </Standalone>
    );
  }
  if (page === "reset-password") {
    return (
      <Standalone>
        <ResetPassword />
      </Standalone>
    );
  }
  if (page === "verify-email") {
    const enter = async () => {
      await session.refetch();
      navigate(HOME, { replace: true });
    };
    return (
      <Standalone>
        <VerifyEmail onConfirmed={enter} />
      </Standalone>
    );
  }
  if (session.data) {
    return <SignedIn config={config.data} user={session.data.user} onSignedOut={config.reload} />;
  }
  return (
    <Standalone>
      <SignIn
        name={name}
        signupAllowed={config.data.signup}
        sendsEmail={config.data.email}
        onSignupChanged={config.reload}
      />
    </Standalone>
  );
}
