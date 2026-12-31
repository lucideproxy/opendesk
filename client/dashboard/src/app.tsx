import type { ServerConfig } from "@opendesk/protocol";
import { useEffect, useLayoutEffect, useMemo, useState } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { auth, expectAuth } from "./api/auth.ts";
import { getServerConfig } from "./api/config.ts";
import { setSessionCheck } from "./api/session-check.ts";
import { Link } from "./components/link.tsx";
import { ErrorNotice, Loading } from "./components/notice.tsx";
import { CenteredCard, CenteredPage, Standalone } from "./components/page.tsx";
import { PendingButton } from "./components/pending-button.tsx";
import { AppShell } from "./components/shell/app-shell.tsx";
import { BrandingProvider, servedName } from "./lib/branding.tsx";
import { MachinesProvider, useMachines } from "./lib/machines.tsx";
import { keepHostLogin, takeHostLogin } from "./lib/pairing-link.ts";
import { HOME, matchPage, navigate, type Page, usePathname } from "./lib/router.ts";
import { type Resource, useResource } from "./lib/use-resource.ts";
import { useTask } from "./lib/use-task.ts";
import { Consoles } from "./screens/consoles.tsx";
import { Machines } from "./screens/machines/machines.tsx";
import { Pair } from "./screens/pair.tsx";
import { ResetPassword } from "./screens/reset-password.tsx";
import { Settings } from "./screens/settings/settings.tsx";
import { SignIn } from "./screens/sign-in.tsx";
import { VerifyEmail } from "./screens/verify-email.tsx";
import { Viewer } from "./screens/viewer/viewer.tsx";
import { type Login, registerBrowser } from "./sdk.ts";

const TITLES: Record<Page["name"], string> = {
  machines: "Machines",
  consoles: "Consoles",
  pair: "Add a computer",
  settings: "Settings",
  "reset-password": "Choose a new password",
  "verify-email": "Confirm your email",
  viewer: "Remote screen",
  "not-found": "Page not found",
};

const OPEN_TO_EVERYONE: readonly Page["name"][] = ["reset-password", "verify-email"];

type SignedInProps = {
  hostLogin: string;
  clearLogin: () => void;
  config: ServerConfig;
  user: { id: string; email: string };
  sessionId: string;
  onSignedOut: () => Promise<void>;
};

function PairScreen({
  login,
  email,
  fragment,
  clearLogin,
}: {
  login: Login;
  email: string;
  fragment: string;
  clearLogin: () => void;
}) {
  const { data, error, reload } = useMachines();
  return (
    <Pair
      machines={data ?? (error ? [] : undefined)}
      login={login}
      email={email}
      fragment={fragment}
      clearLogin={clearLogin}
      onPaired={() => void reload()}
    />
  );
}

function SignedIn({ hostLogin, clearLogin, config, user, sessionId, onSignedOut }: SignedInProps) {
  const pathname = usePathname();
  const page = matchPage(pathname);
  const leaving = useTask();
  const userId = user.id;
  const login = useMemo(() => ({ sessionId, userId }), [sessionId, userId]);

  useEffect(() => {
    registerBrowser(login).catch(() => undefined);
  }, [login]);

  async function signOut() {
    await expectAuth(
      auth.signOut({ fetchOptions: { headers: { "x-opendesk-expected-user": userId } } }),
    );
    await onSignedOut();
  }

  if (page.name === "viewer") {
    return (
      <Viewer
        key={page.machineId}
        machineId={page.machineId}
        login={login}
        routes={config.routes}
        onSignOut={signOut}
      />
    );
  }

  return (
    <MachinesProvider userId={userId}>
      <AppShell
        name={config.name}
        email={user.email}
        pathname={pathname}
        onSignOut={() => void leaving.run(signOut)}
      >
        {leaving.error ? (
          <div className="mx-auto w-full max-w-3xl px-4 pt-4">
            <ErrorNotice message={leaving.error} />
          </div>
        ) : null}
        {page.name === "machines" ? <Machines /> : null}
        {page.name === "consoles" ? <Consoles /> : null}
        {page.name === "pair" ? (
          <PairScreen
            key={sessionId}
            login={login}
            email={user.email}
            fragment={hostLogin}
            clearLogin={clearLogin}
          />
        ) : null}
        {page.name === "settings" ? (
          <Settings
            relayMetered={config.relayMetered === true}
            login={login}
            email={user.email}
            onSignOut={signOut}
          />
        ) : null}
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

function Screens({ config, name }: { config: Resource<ServerConfig>; name: string }) {
  const session = auth.useSession();
  const [firstCheck, setFirstCheck] = useState<"waiting" | "failed" | "done">("waiting");
  const page = matchPage(usePathname()).name;
  const [hostLogin, setHostLogin] = useState(() => (page === "pair" ? window.location.hash : ""));
  if (hostLogin && page !== "pair" && page !== "verify-email") setHostLogin("");
  useLayoutEffect(() => {
    if (page === "pair" && window.location.hash) {
      window.history.replaceState(null, "", window.location.pathname);
      takeHostLogin();
    }
  }, [page]);
  const { refetch } = session;

  useEffect(() => setSessionCheck(() => refetch()), [refetch]);

  useEffect(() => {
    const title = session.data || OPEN_TO_EVERYONE.includes(page) ? TITLES[page] : "Sign in";
    document.title = `${title} - ${name}`;
  }, [name, page, session.data]);

  if (firstCheck !== "done" && !session.isPending) {
    const outcome = session.error && session.error.status !== 401 ? "failed" : "done";
    if (outcome !== firstCheck) setFirstCheck(outcome);
  }

  if (config.error) {
    return (
      <Standalone>
        <CenteredCard scene="horizon" title={`Can't load ${name}`} description={config.error}>
          <Button onClick={() => window.location.reload()}>Try again</Button>
        </CenteredCard>
      </Standalone>
    );
  }
  if (!config.data || (!session.data && firstCheck === "waiting")) {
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
      const saved = takeHostLogin();
      setHostLogin(saved);
      navigate(saved ? "/add" : HOME, { replace: true });
    };
    return (
      <Standalone>
        <VerifyEmail onConfirmed={enter} />
      </Standalone>
    );
  }
  if (session.data) {
    return (
      <SignedIn
        key={session.data.user.id}
        hostLogin={hostLogin}
        clearLogin={() => setHostLogin("")}
        config={config.data}
        user={session.data.user}
        sessionId={session.data.session.id}
        onSignedOut={config.reload}
      />
    );
  }
  if (firstCheck === "failed") {
    return (
      <Standalone>
        <CenteredCard
          scene="horizon"
          title={`Can't load ${name}`}
          description="We couldn't check whether you're signed in. Try again in a moment."
        >
          <PendingButton pending={session.isPending} onClick={() => void refetch()}>
            Try again
          </PendingButton>
        </CenteredCard>
      </Standalone>
    );
  }
  return (
    <Standalone>
      <SignIn
        onConfirmEmail={hostLogin ? () => keepHostLogin(hostLogin) : undefined}
        name={name}
        securityEvents={config.data.securityEvents}
        relayProtection={config.data.relayProtection}
        turnstileSiteKey={config.data.turnstileSiteKey}
        signInOrigin={config.data.signInOrigin}
        hostLogin={hostLogin}
        signupAllowed={config.data.signup}
        sendsEmail={config.data.email}
        onSignupChanged={config.reload}
      />
    </Standalone>
  );
}

export function App() {
  const config = useResource(getServerConfig);
  const name = config.data?.name ?? servedName();
  return (
    <BrandingProvider name={name} branding={config.data?.branding}>
      <Screens config={config} name={name} />
    </BrandingProvider>
  );
}
