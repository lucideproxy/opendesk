import type { Route } from "@opendesk/react";
import { useCallback } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { listMachines } from "../../api/machines.ts";
import { Link } from "../../components/link.tsx";
import { Loading } from "../../components/notice.tsx";
import { CenteredCard, Standalone } from "../../components/page.tsx";
import { HOME } from "../../lib/router.ts";
import { useResource } from "../../lib/use-resource.ts";
import { type Login, viewerCredentials } from "../../sdk.ts";
import { RemoteSession } from "./remote-session.tsx";

type ViewerProps = {
  machineId: string;
  login: Login;
  routes: readonly Route[];
  onSignOut: () => Promise<void>;
};

export function Viewer({ machineId, login, routes, onSignOut }: ViewerProps) {
  const load = useCallback(async () => {
    const machine = (await listMachines(login.userId)).find((entry) => entry.id === machineId);
    return machine ? { machine, credentials: await viewerCredentials(login, machine) } : null;
  }, [machineId, login]);
  const { data, error, reload } = useResource(load);

  if (data) return <RemoteSession {...data} routes={routes} onSignOut={onSignOut} />;

  return (
    <Standalone>
      {error ? (
        <CenteredCard scene="horizon" title="Can't open this machine" description={error}>
          <Button onClick={() => void reload()}>Try again</Button>
        </CenteredCard>
      ) : null}
      {data === undefined && !error ? <Loading label="Loading" /> : null}
      {data === null && !error ? (
        <CenteredCard scene="horizon" title="That machine isn't in your account">
          <Link href={HOME} className={buttonVariants()}>
            Back to machines
          </Link>
        </CenteredCard>
      ) : null}
    </Standalone>
  );
}
